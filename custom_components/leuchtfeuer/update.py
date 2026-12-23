"""Update-Hinweis; installiert wird am Lautsprecher."""

from __future__ import annotations

from homeassistant.components.update import UpdateDeviceClass, UpdateEntity
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .coordinator import LeuchtfeuerConfigEntry, LeuchtfeuerCoordinator
from .entity import LeuchtfeuerEntity

PARALLEL_UPDATES = 0


async def async_setup_entry(
    hass: HomeAssistant,
    entry: LeuchtfeuerConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Update-Hinweis anlegen."""
    async_add_entities([LeuchtfeuerUpdate(entry.runtime_data)])


class LeuchtfeuerUpdate(LeuchtfeuerEntity, UpdateEntity):
    """Installierte und neueste Version aus dem Status, ohne Installieren."""

    _attr_translation_key = "firmware"
    _attr_device_class = UpdateDeviceClass.FIRMWARE

    def __init__(self, coordinator: LeuchtfeuerCoordinator) -> None:
        super().__init__(coordinator, "update")

    @property
    def _update(self) -> dict:
        return self.status.get("update") or {}

    @property
    def available(self) -> bool:
        # ohne newVersion (älterer Lautsprecher) wäre "aktuell" geraten
        return super().available and "newVersion" in self._update

    @property
    def installed_version(self) -> str | None:
        return self.status.get("version") or None

    @property
    def latest_version(self) -> str | None:
        # auch leer, wenn der Hinweis am Lautsprecher ausgeblendet oder abgeschaltet ist
        return self._update.get("newVersion") or self.installed_version

    @property
    def release_url(self) -> str | None:
        return self._update.get("newUrl") or None
