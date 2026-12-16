# Run from the repository root with VHS 2, jq and KubeMask v0.6.0.
# Only the bundled fictional fixture is read. The reply is scripted locally.
Output assets/chat.gif
Require kubemask
Require jq
Set Shell "bash"
Set Width 1274
Set Height 456
Set Padding 34
Set FontSize 24
Set LineHeight 1.16
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set BorderRadius 16
Set Margin 12
Set MarginFill "#325377"
Set Framerate 15
Set TypingSpeed 32ms

Hide
Type@1ms `export PS1='\[\e[1;36m\]$ \[\e[0m\]' PS2='  '; set -e; dir=$(mktemp -d); cp examples/input.yaml "$dir/demo.yaml"; cd "$dir"`
Enter
Type@1ms `scene() { clear; printf '\033[1;36mKubeMask  \033[0;34m/  %s  \033[1;37m%s\033[0m\n\n' "$1" "$2"; }`
Enter
Type@1ms `scene 01 'Find the mismatch in a fictional rollout'`
Enter
Sleep 400ms
Show
Type "kubemask ask demo.yaml | fold -s -w 62"
Enter
Sleep 4s

Hide
Type@1ms `scene 02 'Export the prompt and keep the key private'`
Enter
Sleep 350ms
Show
Type `kubemask chat demo.yaml --compact --usage \`
Enter
Type "  --out prompt.txt --session local.key"
Enter
Sleep 2s
Type `tail -1 prompt.txt | jq -Cc '.labels[]'`
Enter
Sleep 3s

Hide
# Use the aliases just issued for the bundled sample. No provider is called.
Type@1ms `tail -1 prompt.txt | jq -r '.labels[1] | "The selector requires " + .[0] + "=" + .[1] + ".\nThe Pod has " + .[0] + "=" + .[2] + "."' >reply.txt`
Enter
Type@1ms `scene 03 'Decode a simulated chat reply locally'`
Enter
Sleep 350ms
Show
Type "cat reply.txt"
Enter
Sleep 2s
Type "kubemask decode demo.yaml --session local.key --reply reply.txt"
Enter
Sleep 4s
Hide
Type@1ms `rm demo.yaml prompt.txt local.key reply.txt; cd ..; rmdir "$dir"`
Enter
Sleep 250ms
