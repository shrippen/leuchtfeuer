"""Tests für Media-Player, Sensoren, Tasten, Schalter und den Push-Koordinator.

Ausführen (Repo-Wurzel):
    tests/homeassistant/run.sh
oder direkt:
    tests/homeassistant/run.sh
"""

from __future__ import annotations

import asyncio
import copy
from typing import Any
from unittest.mock import patch

import pytest

from homeassistant.components.media_player import (
    ATTR_INPUT_SOURCE,
    ATTR_INPUT_SOURCE_LIST,
    ATTR_MEDIA_ANNOUNCE,
    ATTR_MEDIA_CONTENT_ID,
    ATTR_MEDIA_CONTENT_TYPE,
    ATTR_MEDIA_TITLE,
    ATTR_MEDIA_VOLUME_LEVEL,
    ATTR_MEDIA_VOLUME_MUTED,
    BrowseError,
    BrowseMedia,
    DOMAIN as MP_DOMAIN,
    MediaClass,
    MediaPlayerEntityFeature,
    SERVICE_PLAY_MEDIA,
    SERVICE_SELECT_SOURCE,
    MediaPlayerState,
    SERVICE_BROWSE_MEDIA,
)
from homeassistant.config_entries import SOURCE_REAUTH, ConfigEntryState
from homeassistant.const import (
    ATTR_ENTITY_ID,
    SERVICE_MEDIA_NEXT_TRACK,
    SERVICE_MEDIA_PAUSE,
    SERVICE_MEDIA_STOP,
    SERVICE_TURN_OFF,
    SERVICE_VOLUME_MUTE,
    SERVICE_VOLUME_SET,
    SERVICE_VOLUME_UP,
    STATE_UNAVAILABLE,
)
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ServiceValidationError
from homeassistant.helpers import device_registry as dr

from custom_components.leuchtfeuer.api import CannotConnect, InvalidAuth
from custom_components.leuchtfeuer.coordinator import LeuchtfeuerData, Station
from custom_components.leuchtfeuer.media_player import media_state

from lf_testdata import HOST, SETTINGS, STATUS

MP = "media_player.kuche"
EVENTS = "custom_components.leuchtfeuer.api.LeuchtfeuerClient.events"
HA_BROWSE = "custom_components.leuchtfeuer.media_player.media_source.async_browse_media"
FOLDER = "leuchtfeuer-stations"


async def _idle_events(self):
    """Ereignisstrom, der nichts liefert und offen bleibt."""
    await asyncio.Event().wait()
    yield  # pragma: no cover


@pytest.fixture
async def setup(hass: HomeAssistant, aioclient_mock, mock_entry):
    aioclient_mock.get(f"{HOST}/api/status", json=STATUS)
    aioclient_mock.get(f"{HOST}/api/settings", json=SETTINGS)
    for path in ("volume", "mute", "radio/play", "radio/url", "radio/stop", "announce", "action", "briefing/start"):
        aioclient_mock.post(f"{HOST}/api/{path}", json={"ok": True})
    mock_entry.add_to_hass(hass)
    with patch(EVENTS, _idle_events):
        assert await hass.config_entries.async_setup(mock_entry.entry_id)
        await hass.async_block_till_done()
        yield mock_entry
        assert await hass.config_entries.async_unload(mock_entry.entry_id)


def _push(hass: HomeAssistant, entry, status: dict[str, Any]) -> None:
    coord = entry.runtime_data
    coord.async_set_updated_data(LeuchtfeuerData(status=status, stations=coord.data.stations))


def _last_post(aioclient_mock) -> tuple[str, Any]:
    method, url, body, _ = aioclient_mock.mock_calls[-1]
    assert method == "POST"
    return url.path, body


@pytest.mark.parametrize(
    ("sources", "player", "expected"),
    [
        ([], {"kind": "", "state": "idle"}, MediaPlayerState.IDLE),
        ([{"name": "spotify", "state": "playing"}], {}, MediaPlayerState.PLAYING),
        ([{"name": "spotify", "state": "paused"}], {}, MediaPlayerState.PAUSED),
        (
            [{"name": "announce", "state": "playing"}, {"name": "spotify", "state": "paused", "muted": True}],
            {},
            MediaPlayerState.PLAYING,
        ),
        ([], {"kind": "radio", "state": "buffering"}, MediaPlayerState.BUFFERING),
        ([], {"kind": "radio", "state": "reconnecting"}, MediaPlayerState.BUFFERING),
        ([], {"kind": "radio", "state": "playing"}, MediaPlayerState.PLAYING),
    ],
)
def test_state_mapping(sources, player, expected) -> None:
    assert media_state({"sources": sources, "player": player}) == expected


async def test_briefing_title(hass: HomeAssistant, setup) -> None:
    """Der Dienst nennt das Briefing als Quelle mit Titel "Briefing"; der Titel der Folge gewinnt."""
    status = copy.deepcopy(STATUS)
    status["sources"] = [{"name": "briefing", "state": "playing", "title": "Briefing"}]
    status["activeSource"] = "briefing"
    status["player"] = {"kind": "briefing", "name": "Briefing", "state": "playing", "title": "Folge 7"}
    _push(hass, setup, status)
    await hass.async_block_till_done()
    assert hass.states.get(MP).attributes[ATTR_MEDIA_TITLE] == "Folge 7"


async def test_entities(hass: HomeAssistant, setup) -> None:
    st = hass.states.get(MP)
    assert st.state == MediaPlayerState.PLAYING
    assert st.attributes[ATTR_MEDIA_VOLUME_LEVEL] == 0.3
    assert st.attributes[ATTR_MEDIA_VOLUME_MUTED] is False
    assert st.attributes[ATTR_INPUT_SOURCE_LIST] == ["NDR 2", "Deutschlandfunk"]
    assert st.attributes[ATTR_INPUT_SOURCE] == "NDR 2"
    assert st.attributes[ATTR_MEDIA_TITLE] == "Song - Band"

    assert hass.states.get("sensor.kuche_soc_temperature").state == "51.2"
    assert hass.states.get("sensor.kuche_wi_fi_signal").state == "-58"
    assert hass.states.get("sensor.kuche_next_alarm").state == "2026-10-02T05:30:00+00:00"
    assert hass.states.get("sensor.kuche_active_source").state == "radio"
    assert hass.states.get("sensor.kuche_voice_assistant").state == "idle"
    assert hass.states.get("sensor.kuche_last_heard").state == "wie spät ist es"
    assert hass.states.get("switch.kuche_voice_microphone").state == "on"
    for name in ("briefing", "listen", "stop_all", "chime"):
        assert hass.states.get(f"button.kuche_{name}") is not None

    # Push: Spotify übernimmt
    status = copy.deepcopy(STATUS)
    status["sources"] = [
        {"name": "spotify", "state": "playing", "title": "Track", "artist": "Artist", "album": "Album"},
        {"name": "radio", "state": "paused", "muted": True},
    ]
    status["activeSource"] = "spotify"
    status["player"] = {"kind": "", "state": "idle"}
    status["volume"] = 55
    status["muted"] = True
    _push(hass, setup, status)
    await hass.async_block_till_done()
    st = hass.states.get(MP)
    assert st.attributes[ATTR_INPUT_SOURCE] == "spotify"
    assert st.attributes[ATTR_MEDIA_TITLE] == "Track"
    assert st.attributes["media_artist"] == "Artist"
    assert st.attributes[ATTR_MEDIA_VOLUME_LEVEL] == 0.55
    assert st.attributes[ATTR_MEDIA_VOLUME_MUTED] is True
    assert hass.states.get("sensor.kuche_active_source").state == "spotify"


async def test_media_services(hass: HomeAssistant, setup, aioclient_mock) -> None:
    async def call(service: str, data: dict[str, Any], domain: str = MP_DOMAIN) -> tuple[str, Any]:
        await hass.services.async_call(domain, service, {ATTR_ENTITY_ID: MP, **data}, blocking=True)
        return _last_post(aioclient_mock)

    assert await call(SERVICE_VOLUME_SET, {ATTR_MEDIA_VOLUME_LEVEL: 0.42}) == ("/api/volume", {"volume": 42})
    assert await call(SERVICE_VOLUME_UP, {}) == ("/api/volume", {"delta": 5})
    assert await call(SERVICE_VOLUME_MUTE, {ATTR_MEDIA_VOLUME_MUTED: True}) == ("/api/mute", {"muted": True})
    assert await call(SERVICE_MEDIA_STOP, {}) == ("/api/radio/stop", {})
    assert await call(SERVICE_SELECT_SOURCE, {ATTR_INPUT_SOURCE: "Deutschlandfunk"}) == (
        "/api/radio/play",
        {"index": 1},
    )
    with pytest.raises(ServiceValidationError):
        await call(SERVICE_SELECT_SOURCE, {ATTR_INPUT_SOURCE: "gibt es nicht"})

    url = "https://example.com/stream.mp3"
    play = {ATTR_MEDIA_CONTENT_ID: url, ATTR_MEDIA_CONTENT_TYPE: "music"}
    assert await call(SERVICE_PLAY_MEDIA, play) == (
        "/api/radio/url",
        {"name": "Home Assistant", "url": url, "uuid": ""},
    )
    assert await call(SERVICE_PLAY_MEDIA, {**play, ATTR_MEDIA_ANNOUNCE: True}) == (
        "/api/announce",
        {"url": url, "name": "Home Assistant"},
    )


async def test_play_media_source(hass: HomeAssistant, setup, aioclient_mock) -> None:
    from homeassistant.components.media_source import PlayMedia

    resolved = PlayMedia(url="http://ha.lan:8123/api/tts_proxy/abc.mp3", mime_type="audio/mpeg")
    with patch(
        "custom_components.leuchtfeuer.media_player.media_source.async_resolve_media", return_value=resolved
    ) as resolve:
        await hass.services.async_call(
            MP_DOMAIN,
            SERVICE_PLAY_MEDIA,
            {
                ATTR_ENTITY_ID: MP,
                ATTR_MEDIA_CONTENT_ID: "media-source://tts/cloud?message=Hallo",
                ATTR_MEDIA_CONTENT_TYPE: "music",
                ATTR_MEDIA_ANNOUNCE: True,
            },
            blocking=True,
        )
    assert resolve.call_args.args[1] == "media-source://tts/cloud?message=Hallo"
    assert _last_post(aioclient_mock) == ("/api/announce", {"url": resolved.url, "name": "Home Assistant"})


async def test_custom_services(hass: HomeAssistant, setup, aioclient_mock) -> None:
    await hass.services.async_call(
        "leuchtfeuer", "announce", {ATTR_ENTITY_ID: MP, "tone": "bell", "volume": 40}, blocking=True
    )
    assert _last_post(aioclient_mock) == ("/api/announce", {"tone": "bell", "volume": 40})
    await hass.services.async_call(
        "leuchtfeuer", "announce", {ATTR_ENTITY_ID: MP, "tone": "bell", "everywhere": True}, blocking=True
    )
    assert _last_post(aioclient_mock) == ("/api/announce", {"tone": "bell", "targets": ["*"]})
    await hass.services.async_call("leuchtfeuer", "action", {ATTR_ENTITY_ID: MP, "action": "radio_next"}, blocking=True)
    assert _last_post(aioclient_mock) == ("/api/action", {"action": "radio_next"})
    await hass.services.async_call("leuchtfeuer", "briefing", {ATTR_ENTITY_ID: MP}, blocking=True)
    assert _last_post(aioclient_mock) == ("/api/briefing/start", {})
    with pytest.raises(ServiceValidationError):
        await hass.services.async_call("leuchtfeuer", "announce", {ATTR_ENTITY_ID: MP}, blocking=True)


async def test_button_and_switch(hass: HomeAssistant, setup, aioclient_mock) -> None:
    await hass.services.async_call("button", "press", {ATTR_ENTITY_ID: "button.kuche_listen"}, blocking=True)
    assert _last_post(aioclient_mock) == ("/api/action", {"action": "voice"})

    calls = len(aioclient_mock.mock_calls)
    # Mikrofon ist an: "an" schickt nichts, "aus" schaltet um
    await hass.services.async_call(
        "switch", "turn_on", {ATTR_ENTITY_ID: "switch.kuche_voice_microphone"}, blocking=True
    )
    assert len(aioclient_mock.mock_calls) == calls
    await hass.services.async_call(
        "switch", SERVICE_TURN_OFF, {ATTR_ENTITY_ID: "switch.kuche_voice_microphone"}, blocking=True
    )
    assert _last_post(aioclient_mock) == ("/api/action", {"action": "voice_mute"})


async def test_disconnect_and_reauth(hass: HomeAssistant, aioclient_mock, mock_entry) -> None:
    """Strom bricht ab -> unverfügbar; Status kommt -> verfügbar; 401 -> Reauth."""
    aioclient_mock.get(f"{HOST}/api/status", json=STATUS)
    aioclient_mock.get(f"{HOST}/api/settings", json=SETTINGS)
    mock_entry.add_to_hass(hass)

    step = asyncio.Queue()

    async def events(self):
        while True:
            item = await step.get()
            if isinstance(item, Exception):
                raise item
            yield "status", item

    with (
        patch(EVENTS, events),
        patch("custom_components.leuchtfeuer.coordinator.BACKOFF_MIN", 0),
    ):
        assert await hass.config_entries.async_setup(mock_entry.entry_id)
        await hass.async_block_till_done()
        assert hass.states.get(MP).state == MediaPlayerState.PLAYING

        await step.put(CannotConnect("weg"))
        await hass.async_block_till_done()
        assert hass.states.get(MP).state == STATE_UNAVAILABLE
        assert hass.states.get("sensor.kuche_soc_temperature").state == STATE_UNAVAILABLE

        status = copy.deepcopy(STATUS)
        status["sources"], status["player"] = [], {"kind": "", "state": "idle"}
        await step.put(status)
        await hass.async_block_till_done()
        assert hass.states.get(MP).state == MediaPlayerState.IDLE

        await step.put(InvalidAuth("401"))
        await hass.async_block_till_done()
        assert hass.states.get(MP).state == STATE_UNAVAILABLE
        flows = hass.config_entries.flow.async_progress()
        assert any(f["context"]["source"] == SOURCE_REAUTH for f in flows)

        assert await hass.config_entries.async_unload(mock_entry.entry_id)
        assert mock_entry.state is ConfigEntryState.NOT_LOADED


async def test_setup_auth_failed(hass: HomeAssistant, aioclient_mock, mock_entry) -> None:
    aioclient_mock.get(f"{HOST}/api/status", status=401, json={"error": "invalid API key"})
    mock_entry.add_to_hass(hass)
    assert not await hass.config_entries.async_setup(mock_entry.entry_id)
    assert mock_entry.state is ConfigEntryState.SETUP_ERROR


async def test_player_controls(hass: HomeAssistant, setup, aioclient_mock) -> None:
    """Tasten und Titelbild erscheinen nur, wenn die Quelle sie meldet."""
    aioclient_mock.post(f"{HOST}/api/source/control", json={"ok": True})
    extra = (
        MediaPlayerEntityFeature.PAUSE
        | MediaPlayerEntityFeature.PLAY
        | MediaPlayerEntityFeature.NEXT_TRACK
        | MediaPlayerEntityFeature.PREVIOUS_TRACK
    )
    assert not hass.states.get(MP).attributes["supported_features"] & extra
    assert "entity_picture" not in hass.states.get(MP).attributes

    status = copy.deepcopy(STATUS)
    status["sources"] = [{"name": "bluetooth", "state": "playing", "controls": ["pause", "next"], "cover": "abc"}]
    status["activeSource"] = "bluetooth"
    _push(hass, setup, status)
    await hass.async_block_till_done()
    attrs = hass.states.get(MP).attributes
    assert attrs["supported_features"] & extra == MediaPlayerEntityFeature.PAUSE | MediaPlayerEntityFeature.NEXT_TRACK
    assert "entity_picture" in attrs

    for service, action in ((SERVICE_MEDIA_PAUSE, "pause"), (SERVICE_MEDIA_NEXT_TRACK, "next")):
        await hass.services.async_call(MP_DOMAIN, service, {ATTR_ENTITY_ID: MP}, blocking=True)
        assert _last_post(aioclient_mock) == ("/api/source/control", {"source": "bluetooth", "action": action})


@pytest.mark.parametrize(
    ("device", "manufacturer", "model"),
    [
        ({"manufacturer": "Harman Kardon", "model": "Invoke"}, "Harman Kardon", "Invoke (Leuchtfeuer)"),
        ({"manufacturer": "Leuchtfeuer", "model": "Linux"}, "Leuchtfeuer", "Linux (Leuchtfeuer)"),
        ({"model": "Linux"}, "Leuchtfeuer", "Linux (Leuchtfeuer)"),  # Dienst bis 1.0.4
        (None, "Leuchtfeuer", "Leuchtfeuer"),
    ],
)
async def test_device_info(hass: HomeAssistant, aioclient_mock, mock_entry, device, manufacturer, model) -> None:
    """Hersteller und Modell kommen vom Lautsprecher."""
    aioclient_mock.get(f"{HOST}/api/status", json={**STATUS, "device": device} if device else STATUS)
    aioclient_mock.get(f"{HOST}/api/settings", json=SETTINGS)
    mock_entry.add_to_hass(hass)
    with patch(EVENTS, _idle_events):
        assert await hass.config_entries.async_setup(mock_entry.entry_id)
        await hass.async_block_till_done()
        dev = dr.async_get(hass).async_get_device(identifiers={("leuchtfeuer", mock_entry.unique_id)})
        assert (dev.manufacturer, dev.model) == (manufacturer, model)
        assert await hass.config_entries.async_unload(mock_entry.entry_id)


def _folder(media_id: str, title: str, children: list[BrowseMedia] | None = None) -> BrowseMedia:
    return BrowseMedia(
        media_class=MediaClass.DIRECTORY,
        media_content_id=media_id,
        media_content_type="",
        title=title,
        can_play=False,
        can_expand=True,
        children=children,
    )


async def _browse(hass: HomeAssistant, media_id: str | None = None) -> BrowseMedia:
    """Medienbrowser des Players, neben einer Medienquelle von Home Assistant."""
    data = {ATTR_ENTITY_ID: MP}
    if media_id:
        data |= {ATTR_MEDIA_CONTENT_ID: media_id, ATTR_MEDIA_CONTENT_TYPE: "music"}
    root = _folder("media-source://", "Media Sources", [_folder("media-source://radio_browser", "Radio Browser")])
    with patch(HA_BROWSE, return_value=root):
        result = await hass.services.async_call(
            MP_DOMAIN, SERVICE_BROWSE_MEDIA, data, blocking=True, return_response=True
        )
    return result[MP]


async def _play(hass: HomeAssistant, media_id: str) -> None:
    await hass.services.async_call(
        MP_DOMAIN,
        SERVICE_PLAY_MEDIA,
        {ATTR_ENTITY_ID: MP, ATTR_MEDIA_CONTENT_ID: media_id, ATTR_MEDIA_CONTENT_TYPE: "music"},
        blocking=True,
    )


def _set_stations(entry, stations: list) -> None:
    coord = entry.runtime_data
    coord.async_set_updated_data(LeuchtfeuerData(status=coord.data.status, stations=stations))


async def test_browse_stations(hass: HomeAssistant, setup) -> None:
    """Oberste Ebene: Medienquellen von Home Assistant und der Sender-Ordner."""
    for top in (None, "media-source://"):
        root = await _browse(hass, top)
        assert [c.media_content_id for c in root.children] == ["media-source://radio_browser", FOLDER]

    folder = await _browse(hass, FOLDER)
    assert [(c.title, c.media_content_id, c.can_play) for c in folder.children] == [
        ("NDR 2", "leuchtfeuer-station:s0000000a", True),
        ("Deutschlandfunk", "leuchtfeuer-station:s0000000b", True),
    ]


async def test_browse_without_stations(hass: HomeAssistant, setup) -> None:
    """Keine Sender oder keine Kennungen (Dienst bis 1.0.4): kein Ordner."""
    for stations in ([], [Station("NDR 2", "")]):
        _set_stations(setup, stations)
        root = await _browse(hass)
        assert [c.media_content_id for c in root.children] == ["media-source://radio_browser"]


async def test_browse_without_sources(hass: HomeAssistant, setup) -> None:
    """Ohne nutzbare Medienquelle in Home Assistant bleiben die eigenen Sender."""
    data = {ATTR_ENTITY_ID: MP}
    with patch(HA_BROWSE, side_effect=BrowseError("Media Source not loaded")):
        result = await hass.services.async_call(
            MP_DOMAIN, SERVICE_BROWSE_MEDIA, data, blocking=True, return_response=True
        )
    assert [c.title for c in result[MP].children] == ["NDR 2", "Deutschlandfunk"]


async def test_play_station(hass: HomeAssistant, setup, aioclient_mock) -> None:
    """Die Kennung bestimmt den Sender, auch nach dem Umsortieren."""
    await _play(hass, "leuchtfeuer-station:s0000000b")
    assert _last_post(aioclient_mock) == ("/api/radio/play", {"index": 1})

    _set_stations(setup, list(reversed(setup.runtime_data.data.stations)))
    await _play(hass, "leuchtfeuer-station:s0000000b")
    assert _last_post(aioclient_mock) == ("/api/radio/play", {"index": 0})


async def test_play_gone_station(hass: HomeAssistant, setup, aioclient_mock) -> None:
    calls = len(aioclient_mock.mock_calls)
    with pytest.raises(ServiceValidationError) as err:
        await _play(hass, "leuchtfeuer-station:s0000000f")
    assert err.value.translation_key == "station_gone"
    assert len(aioclient_mock.mock_calls) == calls
