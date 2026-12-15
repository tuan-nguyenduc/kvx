# Record the kvx demo:  make demo  (needs vhs, ttyd and ffmpeg)
# Everything shown is fake data from internal/azure/fake.go.

Output assets/demo.gif

Set Shell zsh
Set FontSize 16
Set Width 1300
Set Height 620
Set Padding 12
Set Theme "Catppuccin Mocha"
Set TypingSpeed 70ms

Hide
Type "clear" Enter
Show

Type "kvx --demo --allow-write --subscription contoso-dev" Sleep 400ms Enter
Sleep 2s

# Browse a vault and fuzzy-find a secret.
Tab Sleep 1.2s
Type "/" Sleep 400ms
Type "admin" Sleep 1.5s
Enter Sleep 800ms

# Reveal the value in place, then mask it again.
Type "v" Sleep 2.5s
Type "v" Sleep 1.2s
Escape Sleep 800ms

# Version history of a secret that has several.
Down Sleep 600ms
Type "H" Sleep 2.5s
Escape Sleep 800ms

# Find a secret across every vault in the subscription.
Type "F" Sleep 1.5s
Type "key" Sleep 2s
Enter Sleep 600ms
Enter Sleep 2.5s

# Delete it. Soft delete, so it stays recoverable — the confirmation says so.
Type "x" Sleep 2.5s
Type "y" Sleep 2s

# D lists what is recoverable, with the time left before Key Vault purges it.
Type "D" Sleep 2.5s
Enter Sleep 2s
Type "y" Sleep 2.5s

Type "q" Sleep 1s
