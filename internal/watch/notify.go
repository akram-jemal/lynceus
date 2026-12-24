package watch

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// The text always travels as an argument or a variable, never inside the
// script, so nothing in it can run as code.
const (
	appleScript = "on run argv\ndisplay notification (item 2 of argv) with title (item 1 of argv)\nend run"
	powerShell  = `$ErrorActionPreference = 'Stop'
[void][Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]
$toast = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$text = $toast.GetElementsByTagName('text')
[void]$text.Item(0).AppendChild($toast.CreateTextNode($env:LYNCEUS_TITLE))
[void]$text.Item(1).AppendChild($toast.CreateTextNode($env:LYNCEUS_TEXT))
$app = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($app).Show([Windows.UI.Notifications.ToastNotification]::new($toast))`
)

func notifyCommand(ctx context.Context, system, title, text string) *exec.Cmd {
	switch system {
	case "darwin":
		return exec.CommandContext(ctx, "osascript", "-e", appleScript, title, text)
	case "windows":
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", powerShell)
		cmd.Env = append(os.Environ(), "LYNCEUS_TITLE="+title, "LYNCEUS_TEXT="+text)
		return cmd
	}
	return exec.CommandContext(ctx, "notify-send", "--app-name=Lynceus", "--", title, text)
}

// Notify shows a desktop notification.
func Notify(title, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return notifyCommand(ctx, runtime.GOOS, title, text).Run()
}
