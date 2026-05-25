# dekh-io

**Upload a video once. Watch it smoothly on any device, any connection.**

dekh-io is a video hosting platform that takes the video files you upload and prepares
them for fast, buffer-free playback everywhere: phones, laptops, smart TVs, slow Wi-Fi
or fast fibre. You don't have to think about formats, resolutions, or conversion. You
upload; we handle the rest.

---

## What you can do

### Upload any common video
Drop in your video file (MP4 and other standard video formats are supported). Large files
are fine, because the platform accepts videos up to a generous size limit out of the box.

### Get adaptive, smooth streaming
Every video you upload is automatically prepared in **three quality levels**:

| Quality | Best for |
|---------|----------|
| **360p** | Slow or mobile data connections, keeps playing without buffering |
| **720p** | Everyday viewing on phones, tablets, and laptops |
| **1080p** | Full HD on big screens and fast connections |

You never have to choose. The video player automatically picks the best quality for the
viewer's screen and internet speed, and switches on the fly if their connection changes,
so playback stays smooth instead of freezing to buffer.

### Track your video while it's getting ready
Right after you upload, your video starts processing in the background. You can check its
status at any time and you'll see one of:

- **Processing**: your video is being prepared (this takes a little while depending on length)
- **Ready**: done! It's ready to stream
- **Failed**: something went wrong with that file and it couldn't be processed

### Share and embed anywhere
Once a video is **Ready**, it has its own streaming link. That link works in standard web
video players and can be embedded in a website or app. Playback works across browsers and
devices, including phones and tablets.

---

## How it works, in plain terms

1. **You upload a video.** You instantly get back a unique video ID and a "processing" status, with no waiting around for the upload page to finish converting.
2. **The platform prepares it in the background.** Your original file is converted into the three quality levels above, split into small pieces for fast streaming.
3. **You check the status** using the video ID until it says "Ready."
4. **You stream it.** Open the video's streaming link in a player and it just plays, at the right quality, automatically.

---

## Good to know

- **Upload now, watch later.** Uploading and processing are separate, so a big upload never blocks you. Come back when it's ready.
- **No quality picking required.** Adaptive streaming chooses the right quality for each viewer automatically. (The individual qualities are also directly accessible if a player wants to lock to one.)
- **Built for many videos at once.** Multiple uploads are processed independently in the background.
- **Status doesn't live forever.** Video status is retained for a period of time after processing (about a week by default), which is plenty for normal upload-then-watch use.

---

## Looking for setup, APIs, or architecture?

This README covers what the platform does for you as a user. For installation, the HTTP
API reference, configuration, and how the system is built, see **[TECHNICAL.md](./TECHNICAL.md)**.
