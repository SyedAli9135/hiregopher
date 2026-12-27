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
- Alert emails may lack a full description. HireGopher looks for the job on the
  company's supported board, or asks the user to paste the description.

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
