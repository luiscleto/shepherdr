# The terminal

The terminal of a terminal's page is [bloodterm](https://github.com/luiscleto/bloodterm) (MIT), unchanged. Reader is the other view.

- `files.sh` gets the release, checks it against the checksum in the script, and takes what the page needs. A new version is two lines there, `version` and `sum`. Set `BLOODTERM` to the release's file to build without a network. Nothing of the release is in this repository.
- `view.js` is all that knows bloodterm. The browser loads it, and with it the rest, once Home is drawn and it has nothing else to do, or at once when a terminal opens before that (`fetchTerminal` in `js/page.js`). If loading ahead fails, nobody hears of it, and opening a terminal asks again. If that fails too, the page says so and has only Reader (`TELL_FAILED` in `page/shell/screen.blood`).
- `page/shell/screen.blood` is the page's side of it: what it is told, and what it tells.
- **Size:** it says how much fits, and the page asks Herdr, once for each size. Every frame then says the size. A font that is more than 300 ms late can change what fits after the first text.
- **WebGPU:** if the graphics card takes longer than 100 ms, the first text is page text, and WebGPU takes over when it is ready.
- **Answers:** what the person does goes to the program as it is. Of what the terminal answers by itself only four things go on, each written anew in a strict form (`page/shell/answers.blood`): whether a picture could be shown, where the cursor is, the focus, and the size. The size goes out only while this page controls, after it asked Herdr for that very size (`TermPage.tell_size`). Herdr answers everything else.
- **Pasting:** the page marks everything a person pastes as a paste, whether the program asked or not, so a shell doesn't run its lines (`wrap_paste` in `page/reader`). Only the message that a computer gets ready for a file goes through the terminal's own paste, which marks it if the program asked.
- **Links:** a tapped link shows its address in a bar of the terminal, or two where a program broke the line and nothing says whether the next one belongs to it. A press there counts only once that has been readable for a moment, so a double tap opens nothing unread.
- **Herdr TUI** has the history itself, so the wheel and a finger ask it to scroll (`askHerdr`).
- **Search:** the button in the header opens and closes the terminal's own search (`Word.Search`). Only a search for a regular expression loads `pattern.wasm`.
- **History:** it keeps 50,000 rows (`Screen.open`), or as many shorter ones as take the same memory: on a phone up to about 90,000. Herdr Core brings only the last 2,000 when a terminal opens. The rest is what comes while it is open, such as the whole conversation that some agents print again at a new size.
- **Keys:** with Herdr Core, a key from the rows or **Keys** becomes what a keyboard would send for it now (`Word.Key`). The page sends that only if it is that very key (`is_stroke` in `page/reader/keys.blood`); otherwise Herdr presses it.
- **Touch as a mouse:** on a touch screen a button in the row below the terminal, after **Msg** and, while an agent runs, **Attach files**, sends taps and swipes to the program and keeps the on-screen keyboard shut (`Desk.as_mouse`). Leaving the page forgets it.
