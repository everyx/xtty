package config

// Template is the file written the first time xtty runs, every setting at
// its default with what it does beside it.
const Template = `# xTTY's settings. Edits reload as you make them.

[appearance]
# "dark", "light", or "" to follow the desktop.
theme = ""
[font]
# The font family. "" asks the desktop's monospace font, then fontconfig's
# monospace; glyphs those lack fall back through fontconfig on their own.
family = ""
# The point size.
size = 13

[terminal]
# Bytes of output kept above the screen.
scrollback = 10485760
# The program to run, as ["fish", "-l"], or [] for your login shell.
shell = []
# Ask before closing a terminal whose program still runs. With shell
# integration (OSC 133) an idle prompt closes without asking; without it,
# every terminal is taken as running.
confirm_close = true
# What a terminal does when its program exits: "close", "keep" or "restart".
# A program that cannot start is shown as an error panel instead.
exit_action = "close"
# Let programs read the clipboard (OSC 52). Off by default, so a program
# cannot read what you copied elsewhere without a prompt; writes are always
# allowed.
clipboard_read = false
# The default cursor shape: "block", "bar" or "underline". Programs can
# still request their own shape at runtime; this is what they reset to.
cursor_style = "block"
# Terminal palette: "" keeps the bundled VS Code light/dark pair; a theme
# name (built-in, a file in the themes/ directory next to this config file,
# or Ghostty's themes) applies to both appearances;
# "light:Name,dark:Name" follows light/dark appearance.
theme = ""
`
