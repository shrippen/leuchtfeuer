"""Media-Player: Lautstärke, Sender, Streams und Durchsagen."""

from __future__ import annotations

from enum import Enum, auto
from typing import Any

import voluptuous as vol

from homeassistant.components import media_source
from homeassistant.components.media_player import (
    ATTR_MEDIA_ANNOUNCE,
    ATTR_MEDIA_EXTRA,
    BrowseError,
    BrowseMedia,
    MediaClass,
    MediaPlayerEntity,
    MediaPlayerEntityFeature,
    MediaPlayerState,
    MediaType,
    async_process_play_media_url,
)
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import ServiceValidationError
from homeassistant.helpers import config_validation as cv, entity_platform
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .const import (
    ACTIONS,
    ATTR_ACTION,
    ATTR_EVERYWHERE,
    ATTR_MINUTES,
    ATTR_NAME,
    ATTR_TONE,
    ATTR_URL,
    ATTR_VOLUME,
    BROWSE_STATION_PREFIX,
    BROWSE_STATIONS,
    BROWSE_STATIONS_TITLE,
    DOMAIN,
    MEDIA_SOURCES_ROOT,
    MOVE_MAX_MINUTES,
    SERVICE_ACTION,
    SERVICE_ANNOUNCE,
    SERVICE_BRIEFING,
    SERVICE_CANCEL_TIMERS,
    SERVICE_MOVE_ALARM,
    SERVICE_START_TIMER,
    TIMER_MAX_MINUTES,
    TIMER_MIN_MINUTES,
    TONES,
)
from .coordinator import LeuchtfeuerConfigEntry, LeuchtfeuerCoordinator, Station
from .entity import LeuchtfeuerEntity

PARALLEL_UPDATES = 0
VOLUME_STEP = 5

FEATURES = (
    MediaPlayerEntityFeature.VOLUME_SET
    | MediaPlayerEntityFeature.VOLUME_MUTE
    | MediaPlayerEntityFeature.VOLUME_STEP
    | MediaPlayerEntityFeature.STOP
    | MediaPlayerEntityFeature.SELECT_SOURCE
    | MediaPlayerEntityFeature.PLAY_MEDIA
    | MediaPlayerEntityFeature.BROWSE_MEDIA
    | MediaPlayerEntityFeature.MEDIA_ANNOUNCE
)

# Player-Tasten, die nur erscheinen, wenn die Quelle sie meldet (sources[].controls)
CONTROL_FEATURES = {
    "play": MediaPlayerEntityFeature.PLAY,
    "pause": MediaPlayerEntityFeature.PAUSE,
    "next": MediaPlayerEntityFeature.NEXT_TRACK,
    "previous": MediaPlayerEntityFeature.PREVIOUS_TRACK,
}

# Zustand des eigenen Players (player.state)
_PLAYER_STATE = {
    "playing": MediaPlayerState.PLAYING,
    "buffering": MediaPlayerState.BUFFERING,
    "reconnecting": MediaPlayerState.BUFFERING,
}


def active_source(status: dict[str, Any]) -> dict[str, Any] | None:
    """Die Quelle im Vordergrund (activeSource), sonst die erste spielende."""
    sources = [s for s in status.get("sources") or [] if isinstance(s, dict)]
    name = status.get("activeSource") or ""
    for src in sources:
        if name and src.get("name") == name:
            return src
    return sources[0] if sources else None


def media_state(status: dict[str, Any]) -> MediaPlayerState:
    """Bildet activeSource/sources/player auf einen Media-Player-Zustand ab."""
    states = {s.get("state") for s in status.get("sources") or [] if isinstance(s, dict)}
    if "playing" in states:
        return MediaPlayerState.PLAYING
    if "paused" in states:
        return MediaPlayerState.PAUSED
    player = status.get("player") or {}
    if player.get("kind") and player.get("state") in _PLAYER_STATE:
        return _PLAYER_STATE[player["state"]]
    return MediaPlayerState.IDLE


class Listing(Enum):
    """Sender-Ordner nur als Eintrag oder mit Inhalt."""

    ENTRY = auto()
    FULL = auto()


def stations_folder(stations: list[Station], listing: Listing) -> BrowseMedia:
    """Ordner der Sender; ohne Kennung (Dienst bis 1.0.4) lässt sich keiner ansprechen."""
    children = [
        BrowseMedia(
            media_class=MediaClass.CHANNEL,
            media_content_id=f"{BROWSE_STATION_PREFIX}{station.station_id}",
            media_content_type=MediaType.MUSIC,
            title=station.name,
            can_play=True,
            can_expand=False,
        )
        for station in stations
        if station.station_id
    ]
    return BrowseMedia(
        media_class=MediaClass.DIRECTORY,
        media_content_id=BROWSE_STATIONS,
        media_content_type=MediaType.MUSIC,
        title=BROWSE_STATIONS_TITLE,
        can_play=False,
        can_expand=True,
        children=children if listing is Listing.FULL else None,
        children_media_class=MediaClass.CHANNEL,
    )


async def async_setup_entry(
    hass: HomeAssistant,
    entry: LeuchtfeuerConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Media-Player und Entity-Services anlegen."""
    async_add_entities([LeuchtfeuerMediaPlayer(entry.runtime_data)])

    platform = entity_platform.async_get_current_platform()
    platform.async_register_entity_service(
        SERVICE_ANNOUNCE,
        {
            vol.Optional(ATTR_URL): cv.string,
            vol.Optional(ATTR_TONE): vol.In(TONES),
            vol.Optional(ATTR_VOLUME): vol.All(vol.Coerce(int), vol.Range(min=1, max=100)),
            vol.Optional(ATTR_EVERYWHERE): cv.boolean,
        },
        "async_leuchtfeuer_announce",
    )
    platform.async_register_entity_service(
        SERVICE_ACTION,
        {vol.Required(ATTR_ACTION): vol.In(ACTIONS)},
        "async_leuchtfeuer_action",
    )
    platform.async_register_entity_service(SERVICE_BRIEFING, None, "async_leuchtfeuer_briefing")
    platform.async_register_entity_service(
        SERVICE_START_TIMER,
        {
            vol.Required(ATTR_MINUTES): vol.All(
                vol.Coerce(float), vol.Range(min=TIMER_MIN_MINUTES, max=TIMER_MAX_MINUTES)
            ),
            vol.Optional(ATTR_NAME): cv.string,
        },
        "async_leuchtfeuer_start_timer",
    )
    platform.async_register_entity_service(SERVICE_CANCEL_TIMERS, None, "async_leuchtfeuer_cancel_timers")
    platform.async_register_entity_service(
        SERVICE_MOVE_ALARM,
        {
            vol.Required(ATTR_MINUTES): vol.All(
                vol.Coerce(int), vol.Range(min=-MOVE_MAX_MINUTES, max=MOVE_MAX_MINUTES)
            )
        },
        "async_leuchtfeuer_move_alarm",
    )


class LeuchtfeuerMediaPlayer(LeuchtfeuerEntity, MediaPlayerEntity):
    """Der Lautsprecher als Media-Player."""

    _attr_name = None  # Gerätename
    _attr_media_content_type = MediaType.MUSIC
    _attr_volume_step = VOLUME_STEP / 100

    def __init__(self, coordinator: LeuchtfeuerCoordinator) -> None:
        super().__init__(coordinator, "media_player")

    @property
    def supported_features(self) -> MediaPlayerEntityFeature:
        features = FEATURES
        for action in (active_source(self.status) or {}).get("controls") or []:
            features |= CONTROL_FEATURES.get(action, MediaPlayerEntityFeature(0))
        return features

    @property
    def media_image_hash(self) -> str | None:
        return (active_source(self.status) or {}).get("cover") or None

    async def async_get_media_image(self) -> tuple[bytes | None, str | None]:
        """Das Titelbild liegt hinter der Anmeldung des Lautsprechers: mit dem API-Schlüssel holen."""
        src = active_source(self.status)
        if not src or not src.get("cover"):
            return None, None
        return await self.coordinator.client.get_cover(src["name"])

    @property
    def state(self) -> MediaPlayerState:
        return media_state(self.status)

    @property
    def volume_level(self) -> float | None:
        st = self.status
        if not st.get("volumeKnown", True) or st.get("volume") is None:
            return None
        return max(0, min(100, int(st["volume"]))) / 100

    @property
    def is_volume_muted(self) -> bool | None:
        return bool(self.status.get("muted")) if "muted" in self.status else None

    @property
    def _stations(self) -> list[Station]:
        return self.coordinator.data.stations if self.coordinator.data else []

    @property
    def source_list(self) -> list[str]:
        return [station.name for station in self._stations]

    @property
    def source(self) -> str | None:
        st = self.status
        player = st.get("player") or {}
        src = active_source(st)
        name = src.get("name") if src else (player.get("kind") or None)
        if name == "radio" or (not name and player.get("kind") == "radio"):
            return player.get("name") or "radio"
        return name

    @property
    def media_title(self) -> str | None:
        src = active_source(self.status) or {}
        player = self.status.get("player") or {}
        # Briefing: Quellentitel ist nur "Briefing", der Spieler kennt den Titel der Folge
        if src.get("name") == "briefing" and player.get("title"):
            return player["title"]
        if src.get("title"):
            return src["title"]
        if src.get("name") in (None, "radio", "alarm", "briefing") and player.get("kind"):
            return player.get("title") or player.get("name") or None
        return None

    @property
    def media_artist(self) -> str | None:
        src = active_source(self.status) or {}
        if src.get("artist"):
            return src["artist"]
        player = self.status.get("player") or {}
        # Webradio: Sendername als "Künstler", wenn der Titel aus dem Stream kommt
        if src.get("name") in (None, "radio") and player.get("kind") == "radio" and player.get("title"):
            return player.get("name") or None
        return None

    @property
    def media_album_name(self) -> str | None:
        return (active_source(self.status) or {}).get("album") or None

    # ---- Steuerung ----

    async def async_set_volume_level(self, volume: float) -> None:
        await self._call(self.coordinator.client.set_volume(round(volume * 100)))

    async def async_volume_up(self) -> None:
        await self._call(self.coordinator.client.volume_delta(VOLUME_STEP))

    async def async_volume_down(self) -> None:
        await self._call(self.coordinator.client.volume_delta(-VOLUME_STEP))

    async def async_mute_volume(self, mute: bool) -> None:
        await self._call(self.coordinator.client.set_mute(mute))

    async def async_media_stop(self) -> None:
        await self._call(self.coordinator.client.radio_stop())

    async def _control(self, action: str) -> None:
        src = active_source(self.status) or {}
        await self._call(self.coordinator.client.control(src.get("name") or "", action))

    async def async_media_play(self) -> None:
        await self._control("play")

    async def async_media_pause(self) -> None:
        await self._control("pause")

    async def async_media_next_track(self) -> None:
        await self._control("next")

    async def async_media_previous_track(self) -> None:
        await self._control("previous")

    async def async_select_source(self, source: str) -> None:
        try:
            index = self.source_list.index(source)
        except ValueError as err:
            raise ServiceValidationError(f"Unbekannter Sender: {source}") from err
        await self._call(self.coordinator.client.radio_play(index))

    async def _play_station(self, station_id: str) -> None:
        """Sender aus dem Medienbrowser: die API spielt nach Platz, also den der Kennung suchen."""
        for index, station in enumerate(self._stations):
            if station.station_id == station_id:
                await self._call(self.coordinator.client.radio_play(index))
                return

        raise ServiceValidationError(translation_domain=DOMAIN, translation_key="station_gone")

    async def _resolve(self, media_id: str) -> str:
        """media-source:// auflösen und relative HA-Adressen absolut machen."""
        if media_source.is_media_source_id(media_id):
            item = await media_source.async_resolve_media(self.hass, media_id, self.entity_id)
            media_id = item.url
        return async_process_play_media_url(self.hass, media_id)

    async def async_play_media(self, media_type: MediaType | str, media_id: str, **kwargs: Any) -> None:
        """Gespeicherter Sender, Durchsage (announce=True) oder Stream als Webradio."""
        if media_id.startswith(BROWSE_STATION_PREFIX):
            await self._play_station(media_id.removeprefix(BROWSE_STATION_PREFIX))
            return

        url = await self._resolve(media_id)
        extra = kwargs.get(ATTR_MEDIA_EXTRA) or {}
        title = extra.get("title") or "Home Assistant"
        if kwargs.get(ATTR_MEDIA_ANNOUNCE):
            await self._call(self.coordinator.client.announce(url=url, name=title))
        else:
            await self._call(self.coordinator.client.radio_url(title, url))

    async def async_browse_media(
        self, media_content_type: MediaType | str | None = None, media_content_id: str | None = None
    ) -> BrowseMedia:
        """Medienquellen von Home Assistant (nur Audio), auf oberster Ebene auch die eigenen Sender."""
        if media_content_id == BROWSE_STATIONS:
            return stations_folder(self._stations, Listing.FULL)

        top = media_content_id in (None, "", MEDIA_SOURCES_ROOT)
        own = top and any(station.station_id for station in self._stations)
        try:
            tree = await media_source.async_browse_media(
                self.hass,
                media_content_id,
                content_filter=lambda item: item.media_content_type.startswith("audio/"),
            )
        except BrowseError:
            if not own:
                raise
            return stations_folder(self._stations, Listing.FULL)  # die eigenen Sender brauchen keine Medienquelle

        if own:
            tree.children = [*(tree.children or []), stations_folder(self._stations, Listing.ENTRY)]
        return tree

    # ---- Entity-Services ----

    async def async_leuchtfeuer_announce(
        self,
        url: str | None = None,
        tone: str | None = None,
        volume: int | None = None,
        everywhere: bool = False,
    ) -> None:
        """leuchtfeuer.announce: Adresse/Medienquelle oder Ton, auf Wunsch auf allen Lautsprechern."""
        if not url and not tone:
            raise ServiceValidationError("url oder tone angeben / give url or tone")
        target = await self._resolve(url) if url else None
        await self._call(
            self.coordinator.client.announce(
                url=target, tone=None if url else tone, volume=volume, everywhere=everywhere
            )
        )

    async def async_leuchtfeuer_action(self, action: str) -> None:
        """leuchtfeuer.action."""
        await self._call(self.coordinator.client.action(action))

    async def async_leuchtfeuer_briefing(self) -> None:
        """leuchtfeuer.briefing."""
        await self._call(self.coordinator.client.briefing_start())

    async def async_leuchtfeuer_start_timer(self, minutes: float, name: str | None = None) -> None:
        """leuchtfeuer.start_timer."""
        await self._call(self.coordinator.client.start_timer(round(minutes * 60), name))

    async def async_leuchtfeuer_cancel_timers(self) -> None:
        """leuchtfeuer.cancel_timers."""
        await self._call(self.coordinator.client.cancel_timers())

    async def async_leuchtfeuer_move_alarm(self, minutes: int) -> None:
        """leuchtfeuer.move_alarm: der nächste Wecker, einmalig; 0 hebt das auf."""
        alarm_id = self.status.get("nextAlarmId")
        if not alarm_id:
            raise ServiceValidationError(translation_domain=DOMAIN, translation_key="no_next_alarm")
        await self._call(self.coordinator.client.move_alarm(alarm_id, minutes))
