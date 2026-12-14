# The README demo. Regenerate docs/demo.gif with VHS (https://github.com/charmbracelet/vhs),
# with journal, git and vim on PATH:
#   vhs docs/demo.tape

Output docs/demo.gif

Set Shell "bash"
Set FontSize 20
Set Width 1000
Set Height 520
Set Padding 24
Set TypingSpeed 55ms

# A throwaway home, so the recording shows no real paths or config.
Hide
Type "unset PROMPT_COMMAND JOURNAL_CONFIG XDG_CONFIG_HOME; export HOME=$(mktemp -d) EDITOR=vim PS1='$ ' && cd && git config --global user.name demo && git config --global user.email demo@example.com && git config --global init.defaultBranch main && git init -q journal && clear"
Enter
Sleep 500ms
Show

Type "journal today"
Sleep 400ms
Enter
Sleep 1.2s
Type "i"
Type "Went for a long walk, then finished the demo."
Sleep 600ms
Escape
Type ":wq"
Sleep 400ms
Enter
Sleep 800ms

Type 'journal commit "walk and a demo"'
Sleep 400ms
Enter
Sleep 1.5s

Type 'cat "$(journal dir)"/*/*/*.md'
Sleep 400ms
Enter
Sleep 1.5s

Type "git -C ~/journal log --oneline"
Sleep 400ms
Enter
Sleep 3s
