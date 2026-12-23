"""Tests für Wecker, Ruhezeit, Schlummertimer, Timer, Gruppe, Update und die Timer-/Wecker-Aktionen.

Ausführen (Repo-Wurzel):
    tests/homeassistant/run.sh
"""

from __future__ import annotations

import asyncio
import copy
from typing import Any
from unittest.mock import patch

import pytest

from homeassistant.const import ATTR_ENTITY_ID, ATTR_FRIENDLY_NAME, STATE_UNAVAILABLE
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError, ServiceValidationError
from homeassistant.helpers import entity_registry as er

from lf_testdata import DEVICE_ID, HOST, SETTINGS, STATUS

MP = "media_player.kuche"
EVENTS = "custom_components.leuchtfeuer.api.LeuchtfeuerClient.events"
WORK = "switch.kuche_alarm_arbeit"
UNNAMED = "switch.kuche_alarm_09_00"
QUIET = "switch.kuche_quiet_hours"
SLEEP = "number.kuche_sleep_timer"
TIMERS = "sensor.kuche_timers"
GROUP = "sensor.kuche_group"
LEAVE = "button.kuche_leave_group"
UPDATE = "update.kuche_software"
POSTS = (
    "alarms/enable",
    "alarms/move",
    "sleep",
    "timers",
    "timers/cancel",
    "group/leave",
)

ALARMS = [
    {"id": "a1", "name": "Arbeit", "time": "07:30", "days": [1, 2, 3, 4, 5], "enabled": True},
    {"id": "a2", "name": "", "time": "09:00", "days": [6], "onDate": "2026-12-26", "enabled": False},
]
QUIET_HOURS = {"enabled": False, "from": "22:00", "to": "07:00", "max": 30, "announce": 30, "ring": 20}

NEW_STATUS: dict[str, Any] = {
    **STATUS,
    "nextAlarmId": "a1",
    "quiet": False,
    "group": {"role": ""},
    "update": {"newVersion": "", "newUrl": ""},
}


def _settings(alarms: list[dict[str, Any]], quiet: dict[str, Any] | None = None) -> dict[str, Any]:
    inner = {**SETTINGS["settings"], "alarms": alarms, "quiet": quiet or QUIET_HOURS}
    return {**SETTINGS, "settings": inner}


def _mock(aioclient_mock, status: dict[str, Any], settings: dict[str, Any], post_status: int = 200) -> None:
    aioclient_mock.clear_requests()
    aioclient_mock.get(f"{HOST}/api/status", json=status)
    aioclient_mock.get(f"{HOST}/api/settings", json=settings)
    body = {"ok": True} if post_status == 200 else {"error": "kaputt / broken"}
    for path in POSTS:
        aioclient_mock.post(f"{HOST}/api/{path}", status=post_status, json=body)
    aioclient_mock.put(f"{HOST}/api/settings/quiet", status=post_status, json=body)


class Speaker:
    """Lautsprecher mit Ereignisstrom, den der Test füttert."""

    def __init__(self, hass: HomeAssistant, aioclient_mock, entry) -> None:
        self.hass = hass
        self.http = aioclient_mock
        self.entry = entry
        self.queue: asyncio.Queue = asyncio.Queue()

    async def events(self) -> None:
        await self.queue.join()
        await self.hass.async_block_till_done()

    async def status(self, status: dict[str, Any]) -> None:
        await self.queue.put(("status", status))
        await self.events()

    async def settings(self, status: dict[str, Any], settings: dict[str, Any]) -> None:
        _mock(self.http, status, settings)
        await self.queue.put(("settings", {"changed": True}))
        await self.events()


@pytest.fixture
async def start(hass: HomeAssistant, aioclient_mock, mock_entry):
    """Richtet den Eintrag mit Status und Einstellungen ein."""
    speaker = Speaker(hass, aioclient_mock, mock_entry)

    async def events(_client):
        while True:
            yield await speaker.queue.get()
            speaker.queue.task_done()

    async def run(status=NEW_STATUS, settings=None, post_status: int = 200) -> Speaker:
        _mock(aioclient_mock, status, _settings(ALARMS) if settings is None else settings, post_status)
        if hass.config_entries.async_get_entry(mock_entry.entry_id) is None:
            mock_entry.add_to_hass(hass)
        assert await hass.config_entries.async_setup(mock_entry.entry_id)
        await hass.async_block_till_done()
        return speaker

    with patch(EVENTS, events):
        yield run
        await hass.config_entries.async_unload(mock_entry.entry_id)


async def _call(hass: HomeAssistant, domain: str, service: str, entity_id: str, **data: Any) -> None:
    await hass.services.async_call(domain, service, {ATTR_ENTITY_ID: entity_id, **data}, blocking=True)


def _writes(aioclient_mock) -> list[tuple[str, str, Any]]:
    return [(m, url.path, body) for m, url, body, _ in aioclient_mock.mock_calls if m != "GET"]


async def test_alarm_switches(hass: HomeAssistant, start, aioclient_mock) -> None:
    await start()
    work = hass.states.get(WORK)
    assert work.state == "on"
    assert work.attributes[ATTR_FRIENDLY_NAME] == "Küche Alarm Arbeit"
    assert work.attributes["time"] == "07:30"
    assert work.attributes["days"] == [1, 2, 3, 4, 5]
    assert "date" not in work.attributes
    unnamed = hass.states.get(UNNAMED)
    assert unnamed.state == "off"
    assert unnamed.attributes["date"] == "2026-12-26"
    assert er.async_get(hass).async_get(WORK).unique_id == f"{DEVICE_ID}_alarm_a1"

    await _call(hass, "switch", "turn_off", WORK)
    await _call(hass, "switch", "turn_on", UNNAMED)
    assert _writes(aioclient_mock) == [
        ("POST", "/api/alarms/enable", {"id": "a1", "enabled": False}),
        ("POST", "/api/alarms/enable", {"id": "a2", "enabled": True}),
    ]


async def test_alarm_added_renamed_removed(hass: HomeAssistant, start) -> None:
    speaker = await start()
    new = {"id": "a3", "name": "Sport", "time": "06:00", "days": [], "enabled": True}
    await speaker.settings(NEW_STATUS, _settings([*ALARMS, new]))
    assert hass.states.get("switch.kuche_alarm_sport").state == "on"

    renamed = [{**ALARMS[0], "name": "Büro"}, {**ALARMS[1], "time": "10:00"}]
    await speaker.settings(NEW_STATUS, _settings(renamed))
    assert hass.states.get(WORK).attributes[ATTR_FRIENDLY_NAME] == "Küche Alarm Büro"
    assert hass.states.get(UNNAMED).attributes[ATTR_FRIENDLY_NAME] == "Küche Alarm 10:00"
    assert er.async_get(hass).async_get(WORK).unique_id == f"{DEVICE_ID}_alarm_a1"

    # a3 ist gelöscht, a2 auch
    await speaker.settings(NEW_STATUS, _settings(renamed[:1]))
    registry = er.async_get(hass)
    for gone in ("switch.kuche_alarm_sport", UNNAMED):
        assert hass.states.get(gone) is None
        assert registry.async_get(gone) is None
    assert hass.states.get(WORK) is not None


async def test_alarm_removed_while_off(hass: HomeAssistant, start, mock_entry) -> None:
    """Gelöscht, während Home Assistant aus war: beim Start aus dem Register."""
    mock_entry.add_to_hass(hass)
    registry = er.async_get(hass)
    old = registry.async_get_or_create(
        "switch", "leuchtfeuer", f"{DEVICE_ID}_alarm_weg", config_entry=mock_entry
    )
    await start()
    assert registry.async_get(old.entity_id) is None
    assert registry.async_get(WORK) is not None


async def test_quiet_hours(hass: HomeAssistant, start, aioclient_mock) -> None:
    speaker = await start()
    state = hass.states.get(QUIET)
    assert state.state == "off"
    assert (state.attributes["from"], state.attributes["to"], state.attributes["active"]) == ("22:00", "07:00", False)

    # frisch lesen: die Grenze wurde inzwischen geändert, nur enabled ändert sich
    _mock(aioclient_mock, NEW_STATUS, _settings(ALARMS, {**QUIET_HOURS, "max": 55}))
    await _call(hass, "switch", "turn_on", QUIET)
    assert _writes(aioclient_mock) == [("PUT", "/api/settings/quiet", {**QUIET_HOURS, "max": 55, "enabled": True})]

    await speaker.settings({**NEW_STATUS, "quiet": True}, _settings(ALARMS, {**QUIET_HOURS, "enabled": True}))
    await speaker.status({**NEW_STATUS, "quiet": True})
    state = hass.states.get(QUIET)
    assert state.state == "on"
    assert state.attributes["active"] is True


async def test_sleep_timer(hass: HomeAssistant, start, aioclient_mock) -> None:
    speaker = await start()
    assert hass.states.get(SLEEP).state == "0"
    await speaker.status({**NEW_STATUS, "sleepSecs": 61})
    assert hass.states.get(SLEEP).state == "2"
    await _call(hass, "number", "set_value", SLEEP, value=45)
    assert _writes(aioclient_mock)[-1] == ("POST", "/api/sleep", {"minutes": 45})


async def test_timers_and_group(hass: HomeAssistant, start, aioclient_mock) -> None:
    speaker = await start()
    assert hass.states.get(TIMERS).state == "0"
    assert hass.states.get(GROUP).state == "none"
    assert hass.states.get(LEAVE).state == STATE_UNAVAILABLE

    timer = {"id": "t1", "name": "Tee", "remaining": 200, "total": 240}
    group = {"role": "lead", "leader": "Küche", "members": ["Küche", "Bad"]}
    await speaker.status({**NEW_STATUS, "timers": [timer], "group": group})
    timers = hass.states.get(TIMERS)
    assert (timers.state, timers.attributes["names"]) == ("1", ["Tee"])
    state = hass.states.get(GROUP)
    assert (state.state, state.attributes["leader"], state.attributes["members"]) == ("lead", "Küche", ["Küche", "Bad"])

    # nur die Restzeit läuft: nichts Neues für den Verlauf
    await speaker.status({**NEW_STATUS, "timers": [{**timer, "remaining": 190}], "group": group})
    assert hass.states.get(TIMERS).last_updated == timers.last_updated

    await _call(hass, "button", "press", LEAVE)
    assert _writes(aioclient_mock)[-1] == ("POST", "/api/group/leave", {})


async def test_update(hass: HomeAssistant, start) -> None:
    speaker = await start()
    state = hass.states.get(UPDATE)
    assert state.state == "off"
    assert state.attributes["installed_version"] == state.attributes["latest_version"] == "2.4.0"
    assert state.attributes["supported_features"] == 0

    url = "https://example.com/release"
    await speaker.status({**NEW_STATUS, "update": {"newVersion": "2.5.0", "newUrl": url}})
    state = hass.states.get(UPDATE)
    assert state.state == "on"
    assert (state.attributes["latest_version"], state.attributes["release_url"]) == ("2.5.0", url)


async def test_timer_actions(hass: HomeAssistant, start, aioclient_mock) -> None:
    await start()
    await _call(hass, "leuchtfeuer", "start_timer", MP, minutes=1.5, name="Tee")
    await _call(hass, "leuchtfeuer", "start_timer", MP, minutes=1440)
    await _call(hass, "leuchtfeuer", "cancel_timers", MP)
    assert _writes(aioclient_mock) == [
        ("POST", "/api/timers", {"seconds": 90, "name": "Tee"}),
        ("POST", "/api/timers", {"seconds": 86400}),
        ("POST", "/api/timers/cancel", {"id": "*"}),
    ]
    for minutes in (0.5, 1441):
        with pytest.raises(Exception, match="value must be"):
            await _call(hass, "leuchtfeuer", "start_timer", MP, minutes=minutes)


async def test_move_alarm(hass: HomeAssistant, start, aioclient_mock) -> None:
    """Der gewählte Wecker, nicht der gerade nächste: nur so lässt sich eine Verschiebung aufheben."""
    await start(status={**NEW_STATUS, "nextAlarmId": "a2"})
    await _call(hass, "leuchtfeuer", "move_alarm", WORK, minutes=-30)
    await _call(hass, "leuchtfeuer", "move_alarm", WORK, minutes=0)
    assert _writes(aioclient_mock) == [
        ("POST", "/api/alarms/move", {"id": "a1", "minutes": -30}),
        ("POST", "/api/alarms/move", {"id": "a1", "minutes": 0}),
    ]
    with pytest.raises(Exception, match="value must be"):
        await _call(hass, "leuchtfeuer", "move_alarm", WORK, minutes=721)


async def test_move_other_switch(hass: HomeAssistant, start, aioclient_mock) -> None:
    await start()
    with pytest.raises(ServiceValidationError) as err:
        await _call(hass, "leuchtfeuer", "move_alarm", QUIET, minutes=10)
    assert err.value.translation_key == "not_an_alarm"
    assert not _writes(aioclient_mock)


@pytest.mark.parametrize("name", ["Alarm", "Wecker"])
async def test_default_alarm_name(hass: HomeAssistant, start, name: str) -> None:
    await start(settings=_settings([{**ALARMS[0], "name": name}]))
    assert hass.states.get("switch.kuche_alarm_07_30").attributes[ATTR_FRIENDLY_NAME] == "Küche Alarm 07:30"


@pytest.mark.parametrize(
    ("domain", "service", "entity_id", "data"),
    [
        ("switch", "turn_off", WORK, {}),
        ("switch", "turn_on", QUIET, {}),
        ("number", "set_value", SLEEP, {"value": 5}),
        ("button", "press", LEAVE, {}),
        ("leuchtfeuer", "start_timer", MP, {"minutes": 5}),
        ("leuchtfeuer", "cancel_timers", MP, {}),
        ("leuchtfeuer", "move_alarm", WORK, {"minutes": 5}),
    ],
)
async def test_api_errors(hass: HomeAssistant, start, domain, service, entity_id, data) -> None:
    await start(status={**NEW_STATUS, "group": {"role": "member"}}, post_status=500)
    with pytest.raises(HomeAssistantError, match="kaputt"):
        await _call(hass, domain, service, entity_id, **data)


async def test_old_speaker(hass: HomeAssistant, start) -> None:
    """Ohne quiet, group, update und alarms/enable: nichts bricht ab."""
    speaker = await start(status=STATUS, settings=SETTINGS)
    for entity_id in (QUIET, GROUP, LEAVE, UPDATE):
        assert hass.states.get(entity_id).state == STATE_UNAVAILABLE
    assert hass.states.get(MP).state != STATE_UNAVAILABLE
    assert hass.states.get(WORK) is None

    # Wecker ja, aber ohne /api/alarms/enable (Status ohne group): keine Schalter
    await speaker.settings(STATUS, _settings(ALARMS))
    assert hass.states.get(WORK) is None

    bare = copy.deepcopy(STATUS)
    del bare["timers"], bare["sleepSecs"]
    await speaker.status(bare)
    for entity_id in (SLEEP, TIMERS):
        assert hass.states.get(entity_id).state == STATE_UNAVAILABLE

    # nach einem Update des Lautsprechers ohne Neuladen
    await speaker.status(NEW_STATUS)
    assert hass.states.get(WORK).state == "on"
    assert hass.states.get(GROUP).state == "none"
