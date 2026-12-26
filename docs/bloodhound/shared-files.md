# Shared files

An agent shares a file with you, and you open it on any device where you use Shepherdr. Ask the agent for it: "share the screenshot with me in Shepherdr".

## For agents

```sh
shepherdr share chart.png report.pdf
shepherdr share --ticket 12 chart.png      # also links it to ticket 12
```

- Shepherdr copies each file as it is now. Later changes aren't shared; share the file again to send a new version.
- Only files can be shared, not folders. Several files can go in a zip.
- Agents can't list, read back or delete shared files.
- In a sandbox that blocks local sockets, the command has to run outside it.

## For you

- **Shared files** is on Home, and in a terminal for that terminal's files. Its number counts files that nobody has listed yet. Listing them on one device clears the number on all.
- Each file says which terminal shared it, when, and how large it is. One that no Herdr terminal shared says **Outside Herdr**.
- Open a file to look at it, or download it. Text and Markdown show in Shepherdr; a PDF is downloaded.
- **Delete** removes Shepherdr's copy for every device. The agent's own file stays where it was.
- **Ask for a file** in a terminal's list puts a ready message in that terminal's message box on a phone, or at its cursor on a computer. It doesn't send it.

## Where the files are

- Shepherdr keeps its copies on your machine until you delete them, in `~/.local/share/shepherdr/shared` unless `-share-dir` says otherwise. Only your account can read them.
- One file may be up to 1 GiB, and all of them together 10 GiB. `-share-limit` and `-share-total` change that. A file over a limit is refused; nothing is deleted to make room.
- Every signed-in device sees every shared file.
- A shared file can't run as part of Shepherdr, whatever is in it.
