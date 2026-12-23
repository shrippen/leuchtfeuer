"""Schalter: Mikrofon des Sprachassistenten, Ruhezeit und je ein Wecker."""

from __future__ import annotations

from typing import Any

import voluptuous as vol

from homeassistant.components.switch import DOMAIN as SWITCH_DOMAIN, SwitchEntity
from homeassistant.core import HomeAssistant, callback
from homeassistant.exceptions import ServiceValidationError
from homeassistant.helpers import entity_platform, entity_registry as er
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .const import ATTR_MINUTES, DOMAIN, MOVE_MAX_MINUTES, SERVICE_MOVE_ALARM
from .coordinator import LeuchtfeuerConfigEntry, LeuchtfeuerCoordinator
from .entity import LeuchtfeuerEntity

PARALLEL_UPDATES = 0

# So heißen neue Wecker in der Weboberfläche; der Schalter hieße sonst „Wecker Wecker“
DEFAULT_ALARM_NAMES = ("Alarm", "Wecker")


async def async_setup_entry(
    hass: HomeAssistant,
    entry: LeuchtfeuerConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Schalter anlegen."""
    coordinator = entry.runtime_data
    async_add_entities([LeuchtfeuerMicSwitch(coordinator), LeuchtfeuerQuietSwitch(coordinator)])
    _follow_alarms(hass, entry, async_add_entities)

    entity_platform.async_get_current_platform().async_register_entity_service(
        SERVICE_MOVE_ALARM,
        {
            vol.Required(ATTR_MINUTES): vol.All(
                vol.Coerce(int), vol.Range(min=-MOVE_MAX_MINUTES, max=MOVE_MAX_MINUTES)
            )
        },
        "async_leuchtfeuer_move_alarm",
    )


def _alarms(coordinator: LeuchtfeuerCoordinator) -> list[dict[str, Any]] | None:
    """Die Wecker, sofern der Lautsprecher sie schalten kann, sonst None.

    /api/alarms/enable kam zugleich mit dem Statusfeld group.
    """
    data = coordinator.data
    if not data or "group" not in data.status:
        return None
    return data.alarms


def _follow_alarms(
    hass: HomeAssistant,
    entry: LeuchtfeuerConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Je Wecker ein Schalter: neue anlegen, gelöschte aus dem Entity-Register entfernen."""
    coordinator = entry.runtime_data
    prefix = f"{entry.unique_id or entry.entry_id}_alarm_"
    known: set[str] | None = None

    @callback
    def sync() -> None:
        nonlocal known
        alarms = _alarms(coordinator)
        if alarms is None:
            return
        ids = {str(a["id"]) for a in alarms}
        if ids == known:
            return

        # auch Wecker, die gelöscht wurden, während Home Assistant aus war
        registry = er.async_get(hass)
        for item in er.async_entries_for_config_entry(registry, entry.entry_id):
            if item.domain != SWITCH_DOMAIN or not item.unique_id.startswith(prefix):
                continue
            if item.unique_id.removeprefix(prefix) not in ids:
                registry.async_remove(item.entity_id)

        async_add_entities(LeuchtfeuerAlarmSwitch(coordinator, i) for i in sorted(ids - (known or set())))
        known = ids

    sync()
    entry.async_on_unload(coordinator.async_add_listener(sync))


class LeuchtfeuerSwitch(LeuchtfeuerEntity, SwitchEntity):
    """Gemeinsames: Home Assistant bietet leuchtfeuer.move_alarm an jedem Schalter an."""

    async def async_leuchtfeuer_move_alarm(self, minutes: int) -> None:
        """leuchtfeuer.move_alarm an einem Schalter, der kein Wecker ist."""
        raise ServiceValidationError(translation_domain=DOMAIN, translation_key="not_an_alarm")


class LeuchtfeuerMicSwitch(LeuchtfeuerSwitch):
    """An = Mikrofon offen (voice.muted false); umschalten über die Aktion voice_mute."""

    _attr_translation_key = "voice_microphone"

    def __init__(self, coordinator: LeuchtfeuerCoordinator) -> None:
        super().__init__(coordinator, "voice_microphone")

    @property
    def is_on(self) -> bool | None:
        voice = self.status.get("voice")
        return None if voice is None else not voice.get("muted", False)

    async def _set(self, on: bool) -> None:
        # voice_mute schaltet um: nur senden, wenn der Zustand abweicht
        current = self.is_on
        if current is not None and current != on:
            await self._call(self.coordinator.client.action("voice_mute"))

    async def async_turn_on(self, **kwargs: Any) -> None:
        await self._set(True)

    async def async_turn_off(self, **kwargs: Any) -> None:
        await self._set(False)


class LeuchtfeuerQuietSwitch(LeuchtfeuerSwitch):
    """Ruhezeit ein oder aus (settings.quiet.enabled)."""

    _attr_translation_key = "quiet_hours"

    def __init__(self, coordinator: LeuchtfeuerCoordinator) -> None:
        super().__init__(coordinator, "quiet_hours")

    @property
    def _quiet(self) -> dict[str, Any] | None:
        return self.coordinator.data.quiet if self.coordinator.data else None

    @property
    def available(self) -> bool:
        return super().available and self._quiet is not None

    @property
    def is_on(self) -> bool | None:
        return None if self._quiet is None else bool(self._quiet.get("enabled"))

    @property
    def extra_state_attributes(self) -> dict[str, Any]:
        quiet = self._quiet or {}
        return {"from": quiet.get("from"), "to": quiet.get("to"), "active": bool(self.status.get("quiet"))}

    async def async_turn_on(self, **kwargs: Any) -> None:
        await self._call(self.coordinator.client.set_quiet(True))

    async def async_turn_off(self, **kwargs: Any) -> None:
        await self._call(self.coordinator.client.set_quiet(False))


class LeuchtfeuerAlarmSwitch(LeuchtfeuerSwitch):
    """Ein Wecker aus settings.alarms; die Kennung bleibt beim Umbenennen gleich."""

    _attr_translation_key = "alarm"

    def __init__(self, coordinator: LeuchtfeuerCoordinator, alarm_id: str) -> None:
        super().__init__(coordinator, f"alarm_{alarm_id}")
        self._alarm_id = alarm_id
        self._attr_translation_placeholders = {"name": self._label}

    @property
    def _alarm(self) -> dict[str, Any] | None:
        for alarm in _alarms(self.coordinator) or []:
            if str(alarm["id"]) == self._alarm_id:
                return alarm
        return None

    @property
    def _label(self) -> str:
        """Name des Weckers, ohne eigenen Namen die Uhrzeit."""
        alarm = self._alarm or {}
        name = str(alarm.get("name") or "")
        return str(alarm.get("time") or name) if name in ("", *DEFAULT_ALARM_NAMES) else name

    @property
    def available(self) -> bool:
        return super().available and self._alarm is not None

    @property
    def is_on(self) -> bool | None:
        return None if self._alarm is None else bool(self._alarm.get("enabled"))

    @property
    def extra_state_attributes(self) -> dict[str, Any] | None:
        if (alarm := self._alarm) is None:
            return None
        attrs = {"time": alarm.get("time"), "days": list(alarm.get("days") or [])}
        if alarm.get("onDate"):
            attrs["date"] = alarm["onDate"]
        return attrs

    @callback
    def _handle_coordinator_update(self) -> None:
        """Nach dem Umbenennen den Namen neu bilden."""
        if self._alarm is not None and self.translation_placeholders["name"] != self._label:
            self._attr_translation_placeholders = {"name": self._label}
            # Home Assistant merkt sich den Namen und verwirft ihn beim Platzhalter nicht selbst
            self.__dict__.pop("name", None)
        super()._handle_coordinator_update()

    async def async_turn_on(self, **kwargs: Any) -> None:
        await self._call(self.coordinator.client.enable_alarm(self._alarm_id, True))

    async def async_turn_off(self, **kwargs: Any) -> None:
        await self._call(self.coordinator.client.enable_alarm(self._alarm_id, False))

    async def async_leuchtfeuer_move_alarm(self, minutes: int) -> None:
        """leuchtfeuer.move_alarm: einmalig; 0 hebt das auf."""
        await self._call(self.coordinator.client.move_alarm(self._alarm_id, minutes))
