<img src="assets/icon-128.png" width="96" align="right" alt="">

# Insta Downloader

Paste the URL of a public Instagram post or reel, preview it, and save the images and
videos you pick to your Downloads folder. No login. Linux and Windows, English and Turkish.

| Pick images from a post | Play a reel before saving (Turkish) |
|---|---|
| ![A post with five images, four of them selected](docs/gallery.png) | ![A reel playing in the app](docs/video.png) |

<sub>Images in the screenshots: NASA</sub>

## Install

Get the file for your system from [Releases](../../releases/latest):

| System | File | How |
|---|---|---|
| Ubuntu 22.04+, Debian 12+, Mint | `.deb` | `sudo apt install ./insta-downloader_*.deb` |
| Fedora | `.rpm` | `sudo dnf install ./insta-downloader-*.rpm` |
| Arch, Manjaro | `.pkg.tar.zst` | `sudo pacman -U insta-downloader-*.pkg.tar.zst` |
| Windows 10/11 | `InstaDownloader.exe` | No install, just run it |

On Windows, SmartScreen may warn because the file isn't signed: choose *More info → Run anyway*.
It uses the WebView2 runtime that Windows 11 and up-to-date Windows 10 already include.

## Limits

- Public posts only; no private posts, stories or whole profiles.
- Instagram may refuse requests for a while after many downloads.
- Only download what you have the right to use.

## Build

Go 1.26+. Linux also needs `libwebkit2gtk-4.1-dev`.

```sh
go build -o build/insta-downloader .
GOOS=windows go build -ldflags "-H windowsgui" -o build/InstaDownloader.exe .
```

Pushing a tag such as `v1.0.0` builds all packages and publishes a release.

Not affiliated with or endorsed by Instagram or Meta.
