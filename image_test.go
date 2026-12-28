package wumpkit

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestImage_URLHelpersAndAssetHashes(t *testing.T) {
	assert.Contains(t, EmojiURL(99, ImageFormatGIF, 0), ".gif")
	assert.Contains(t, StickerURL(99, ImageFormatGIF), ".gif")
	assert.Contains(t, GuildIconURL(1, "a_anim", ImageFormatDefault, 0), ".gif")
	assert.Contains(t, GuildIconURL(1, "static", ImageFormatDefault, 0), ".png")

	g := &Guild{
		ID:              10,
		Icon:            "iconhash",
		Banner:          "bannerhash",
		Splash:          "splashhash",
		DiscoverySplash: "discohash",
	}
	assert.Contains(t, g.BannerURL(), "/banners/10/bannerhash.png")
	assert.Contains(
		t,
		g.BannerURLWith(ImageFormatWebP, ImageSize512),
		"/banners/10/bannerhash.webp",
	)
	assert.Contains(t, g.SplashURLWith(ImageFormatPNG, 0), "/splashes/10/splashhash.png")
	assert.Contains(t, g.DiscoverySplashURL(), "/discovery-splashes/10/discohash.png")

	pg := &PartialGuild{ID: 10, Icon: "iconhash", Banner: "pbanner"}
	assert.Contains(t, pg.BannerURL(), "/banners/10/pbanner.png")

	u := &User{
		ID:                   20,
		Avatar:               "av",
		Banner:               "ubanner",
		AvatarDecorationData: &AvatarDecorationData{Asset: "deco_1"},
	}
	assert.Contains(t, u.BannerURL(), "/banners/20/ubanner.png")
	assert.Contains(t, u.AvatarDecorationURL(), "/avatar-decoration-presets/deco_1.png")
	assert.Contains(t, u.AvatarDecorationURLWith(ImageSize128), "size=128")

	app := &Application{ID: 30, Icon: "aicon", CoverImage: "acover"}
	assert.Contains(
		t,
		app.CoverImageURLWith(ImageFormatWebP, ImageSize256),
		"/app-icons/30/acover.webp",
	)

	assert.Empty(t, GuildIconURL(1, "", ImageFormatDefault, 0))
	assert.Empty(t, UserAvatarURL(1, "", ImageFormatDefault, 0))
	assert.Empty(t, RoleIconURL(1, "", ImageFormatDefault, 0))
	assert.Empty(t, TeamIconURL(1, "", ImageFormatDefault, 0))
	assert.Empty(t, AvatarDecorationURL("", 0))
	assert.Contains(t, DefaultUserAvatarURL(-1), "/embed/avatars/0.png")
}
