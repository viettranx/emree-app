# How to report a problem

## Look here first

| What you see | What usually helps |
|---|---|
| The app says a model does not fit | Close other large programs, or choose a smaller model on the page "Models" |
| Answers are very slow | The model may be running without the graphics card. Update the driver of the card, restart the app and try a smaller model |
| A download stops | Check the free disk space and the network, then start it again. It goes on where it stopped |
| Windows warns about the installer | It is not signed yet: "More info", then "Run anyway" |
| No sound is recognised | Allow the microphone for Emree in the settings of your system |
| No clips play on Ubuntu | `sudo apt install gstreamer1.0-libav` |

Then check that you have the newest version (Settings > About) and search the [open and closed issues](https://github.com/nextlevelbuilder/emree-app/issues?q=is%3Aissue).

## What to send

Open a [problem report](https://github.com/nextlevelbuilder/emree-app/issues/new?template=bug.yml). The form asks for:

1. **What you did**, step by step, from the start of the app.
2. **What happened** and what you expected. Copy the message on the screen word for word.
3. **Version, system, graphics card and memory.** The version is at the bottom left of the window.
4. **The model** that was in use. Its name is at the top of a chat.
5. **The problem report file.** Settings > Data and storage > Problem report file > Create file. It holds the version, the type of computer, a few counts and the activity log with private text hidden. It has none of your documents, chats or folder names. Open it and read it before you attach it: an issue is public.

A picture or a short screen recording helps a lot. Cover names and private content first.

If the app does not start at all, attach `logs/app.log` from the data folder:

| System | Data folder |
|---|---|
| macOS | `~/Library/Application Support/local.localai.desktop` |
| Windows | `%LOCALAPPDATA%\local.localai.desktop` |
| Ubuntu | `~/.local/share/local.localai.desktop` |

**Never attach the whole data folder.** It holds your chats and documents.

## A wrong answer

Models make mistakes, small ones more often. It is a problem of the app when a number in a report differs from the file, when text of a document is missing, when the assistant says that it did something it did not do, or when a workflow stops. For these, please add the smallest invented file that shows it.

## Security

Do not open an issue for a security problem. [SECURITY.md](../SECURITY.md) says how to report it privately.
