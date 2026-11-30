# Stage 7 research — favorites API (2026-11-30)

Method: ordinary GETs of the public favorites shell and of the web app's
public JavaScript bundles. No authenticated request was made.

## Read from the site's code

- The favorites list is not in the HTML. The web app runs a GraphQL
  query on `https://production-graphql.eu-sharedservices.olxcdn.com/graphql`
  (`graphqlGatewayUrl` in the page configuration), field
  `clientCompatibleObservedAds(limit: 150, offset)`, with
  `Authorization: Bearer <access token>`.
- REST, base `https://www.olx.ro/api/v1/`: `GET
  users/me/observed-ads/ids`, `POST users/me/observed-ads` `{ad_id}`,
  `DELETE users/me/observed-ads/{id}`.
- The access token lasts 15 minutes (its `exp - iat`). The web app
  renews it through its sign-in provider; the renewal secret is not in
  the cookies or headers a user copies from a request.

## Not verified

- That the gateway accepts this app's request (headers, `X-Site-Code:
  olxro`, honest User-Agent) and the exact response shape. The parser
  fixture is synthetic.
- The add/remove calls: implemented as read from the code, with
  `Version: v1.19`, tested only against a local server.
