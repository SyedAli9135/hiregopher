# Job sources

Every source needs an entry here before its code is written. Limits are enforced in code
and must survive a restart. Always show the source name and link to the original posting.

| Source | Access | Known rules | Our limit | Milestone |
|---|---|---|---|---|
| [Remotive](https://remotive.com/api-documentation) | Public JSON API | Credit and link back; do not repost to other job sites; about 4 requests a day at most | Every 6 hours | 1 |
| [RemoteOK](https://remoteok.com/api) | Public JSON API | Credit and link back with a normal followed link; do not use its logo | Every 6 hours | 1 |
| We Work Remotely | Public RSS feed | Anyone may use the [feed](https://weworkremotely.com/remote-job-rss-feed); credit links to We Work Remotely | Every 6 hours | 1 |
| [Greenhouse](https://developers.greenhouse.io/job-board.html) | Public Job Board API | No login for reading; requests may be rate limited | Every 12 hours per company | 6 |
| [Lever](https://github.com/lever/postings-api) | Public Postings API | Published jobs are public and may be collected by third parties | Every 12 hours per company | 6 |
| [Ashby](https://developers.ashbyhq.com/docs/public-job-posting-api) | Public Job Postings API | No login; offered for careers pages, with no limits stated | Every 12 hours per company | 6 |
| LinkedIn alerts | The user's own mailbox | Read emails only; never open LinkedIn pages automatically | Once a day with `run`, or on request | 4B |

The Remotive and RemoteOK rules come from notices in their API responses, and the We
Work Remotely rule from its feed page, all seen on 2026-12-26. The board rules come from the linked documentation, read on the same day.
The limits of 6 and 12 hours are our own choices.

## Company boards

`companies` in the settings file lists careers pages to follow. Paste a link such as
`https://jobs.lever.co/example`. Remote jobs are kept, and so are office jobs whose post
offers help with a visa or moving. At most four requests run at the same time. Greenhouse has no field for remote work, so the location or title must say it.
Greenhouse and Lever pages hosted in the EU region are not supported yet.

## Checklist for a new source

- [ ] Terms read, with the date and rules recorded above
- [ ] Public feed or official API, with no login or bot protection bypassed
- [ ] Generic app name in requests, with no personal details
- [ ] Timeout, response size limit and request limit
- [ ] Saved test sample with invented or minimal content
- [ ] Source name and original link shown in the dashboard
