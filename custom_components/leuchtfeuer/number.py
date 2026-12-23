"""Zahl: Schlummertimer in Minuten."""

from __future__ import annotations

from math import ceil

from homeassistant.components.number import NumberDeviceClass, NumberEntity, NumberMode
from homeassistant.const import UnitOfTime
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .const import SLEEP_MAX_MINUTES
from .coordinator import LeuchtfeuerConfigEntry, LeuchtfeuerCoordinator
from .entity import LeuchtfeuerEntity

PARALLEL_UPDATES = 0


async def async_setup_entry(
    hass: HomeAssistant,
    entry: LeuchtfeuerConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Schlummertimer anlegen."""
    async_add_entities([LeuchtfeuerSleepNumber(entry.runtime_data)])


class LeuchtfeuerSleepNumber(LeuchtfeuerEntity, NumberEntity):
    """Restzeit des Schlummertimers, angebrochene Minuten zählen voll; 0 = aus."""

    _attr_translation_key = "sleep_timer"
    _attr_device_class = NumberDeviceClass.DURATION
    _attr_native_unit_of_measurement = UnitOfTime.MINUTES
    _attr_native_min_value = 0
    _attr_native_max_value = SLEEP_MAX_MINUTES
    _attr_native_step = 1
    _attr_mode = NumberMode.BOX

    def __init__(self, coordinator: LeuchtfeuerCoordinator) -> None:
        super().__init__(coordinator, "sleep_timer")

    @property
    def available(self) -> bool:
        return super().available and "sleepSecs" in self.status

    @property
    def native_value(self) -> int:
        return ceil((self.status.get("sleepSecs") or 0) / 60)

    async def async_set_native_value(self, value: float) -> None:
        await self._call(self.coordinator.client.set_sleep(int(value)))
