# LinkedIn support

| Area | HireGopher | User |
|---|---|---|
| Sign-in | Uses LinkedIn's official login | Approves access |
| Profile data | Imports the official data export or a profile saved as PDF | Requests and downloads it |
| Profile improvements | Suggests headline, About, experience and skills | Pastes in chosen changes |
| Job discovery | Reads alert emails and accepts pasted jobs | Creates alerts on LinkedIn |
| Applications | Prepares documents and tracks progress | Submits on LinkedIn |
| Posts | Drafts, then publishes through the official API | Approves every post |
| Messages and connection notes | Drafts text | Sends it |

## Limits

- The app does not scrape LinkedIn, control its website or ask for a LinkedIn password.
- LinkedIn has no open API for job search, Easy Apply or personal messages.
- Alert emails have no full description. If the same job is on a followed company board,
  that copy is shown. Otherwise the user pastes the description into the dashboard.

## Job alerts

Without mailbox access: save an alert email as `.eml` (in Gmail, **Download message**) and
run `hiregopher alerts <file or folder>`.

To read alerts automatically from Gmail:

1. Create job alerts on LinkedIn and choose to receive them by email.
2. Open an alert email in Gmail and choose **Filter messages like these**. Apply a new label
   named `job-alerts`, and include matching emails that you already have.
3. Turn on 2-step verification in your Google account, then create an app password. It can
   open your whole mailbox, so treat it like your main password. HireGopher opens only the
   `job-alerts` label and changes nothing.
4. Run this, paste the app password, press Enter and then Ctrl+D:
   `(umask 077; cat > ~/.config/hiregopher/mail-password)`
5. Set `mail.user` in `~/.config/hiregopher/config.json` to your email address:
   `"mail": {"user": "you@example.com"}`
6. Run `hiregopher alerts`.

**Get new jobs** in the dashboard and `hiregopher run` now read alerts too. For another mail
provider, also set `mail.server` and `mail.folder`. To disconnect, delete the app password in
your Google account and the `mail-password` file.

## API setup

Needed only for sign-in and publishing. Everything else works without it.

1. Create an app in the LinkedIn Developer Portal and link it to a LinkedIn Page.
2. Add **Sign In with LinkedIn using OpenID Connect** and **Share on LinkedIn**.
3. Store the client secret in the private config folder, never in this repository.

Exact steps, permissions and token lifetimes must be checked against the current docs
during experiment E3 and again when milestone 4C starts:

- [Getting access](https://learn.microsoft.com/en-us/linkedin/shared/authentication/getting-access)
- [Share on LinkedIn](https://learn.microsoft.com/en-us/linkedin/consumer/integrations/self-serve/share-on-linkedin)
- [Data portability](https://www.linkedin.com/help/linkedin/answer/a6214075)
