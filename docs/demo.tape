# Record the dashboard with made-up data; no GitHub, herdr, omp or Codex calls.
# From the repository root: env -u NO_COLOR -u CI vhs docs/demo.tape
Output "docs/demo.gif"
Set Shell "bash"
Set FontSize 13
Set Width 1600
Set Height 900
Set Padding 12
Set Theme "Catppuccin Mocha"
Set TypingSpeed 40ms
Env TERM "xterm-256color"
Env COLORTERM "truecolor"
Env CUTIE_TRACKERS "github,clickup,linear"
Env BASH_SILENCE_DEPRECATION_WARNING "1"
Env PS1 "$ "

Hide
Type "CUTIE_DEMO=1 go run ." Enter
Wait+Screen@60s /Mine 5/
Sleep 2s
Show

# Your own PR that needs work: its reviewers, checks and threads.
Sleep 1s
Down Sleep 3s
Type "]]]]]]]]]]]]" Sleep 3s
# A PR waiting for your review, and the approval confirmation (demo mode only simulates it).
Tab Sleep 1s
Down Sleep 3s
Type "V" Sleep 3s
Escape Sleep 1s
# History, usage, actions and help.
Type "H" Sleep 3s
Type "H" Sleep 1s
Type "U" Sleep 3s
Type "U" Sleep 1s
Type "A" Sleep 3s
Type "A" Sleep 1s
Type "?" Sleep 3s
Type "?" Sleep 1s

Hide
Type "q" Sleep 1s
