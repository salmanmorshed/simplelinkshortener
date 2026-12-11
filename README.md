# simplelinkshortener

simplelinkshortener is a small, self-contained service for running your own private link shortener.

## Installation

Prebuilt binaries for Linux, macOS, and Windows are available on the [releases page](https://github.com/salmanmorshed/simplelinkshortener/releases).

To build from source:

```bash
go install "github.com/salmanmorshed/simplelinkshortener@latest"
```

## Usage

### 1. Initialize

```bash
$ ./simplelinkshortener init
```

This writes `config.yml` in the current directory and creates the first user. Pass the global `--config` flag to use a different config file.

### 2. Start the server

```bash
$ ./simplelinkshortener start
```

This serves the web UI and the API.

## Configuration

`init` generates config file with sensible defaults.

#### Database

- **`database.type`** — `sqlite3` or `postgresql`.
- **`database.name`** — Name of PostgreSQL database. Used as file name/path for SQLite.
- **`database.host`**, **`database.port`**, **`database.username`**, **`database.password`** — Connection settings for PostgreSQL only. Ignored for SQLite.
- **`database.extra_args`** — Driver options that `init` fills in for you. Leave them alone unless your database provider requires something specific.

#### Server

- **`server.host`**, **`server.port`** — Host and port of the server. **Tip**: Behind a reverse proxy (e.g. nginx), keep the generated `127.0.0.1:8000` and forward all traffic there; otherwise use your shortener domain on port `80` or `443`.
- **`server.use_reverse_proxy`** - If you intend to run it behind a reverse proxy, set it to `true`. If enabled, config must also provide `server.custom_origin` and `server.trusted_prefixes`.
  - **`server.custom_origin`** — The public address of the shortener. Typically the address is derived from `server.host` and `server.port`. Only necessary when the server is running behind a reverse proxy.
  - **`server.trusted_prefixes`** — The list of IP address prefix(s) of all proxies between the service and public internet. Only necessary when the server is running behind a reverse proxy. **Why?**: It is required for the built-in rate limiter to fuction properly.
- **`server.use_tls`** — Turn on if the server should serve HTTPS itself, then set `server.tls_certificate` and `server.tls_private_key` to your certificate and key files. Leave it off behind a reverse proxy that already handles HTTPS.
- **`server.use_cache`** — Enable a light in-memory cache for recently visited links. Speeds up responses and reduces database load. **Note**: When enabled, the the cache flushes the tracked visit count back to the database periodically and before shutdown.
- **`server.cache_capacity`** — Maximum number of links the cache keeps. Defaults to 10.
  - **`server.cache_ttl`** — How long (seconds) the cache keeps cold links before eviction. Defaults to 3600.
  - **`server.cache_cycle`** — How often (seconds) the cache flushes tracked visit back to the database. Defaults to 60.
- **`server.use_cors`**, **`server.cors_origins`** — Should be left disabled. Only needed if you intend to use a web app served from a different origin that calls the API from a browser. **Tip**: You can set `home_redirect` to send users to a custom web app of your own.

#### Others
- **`home_redirect`** — Setting this will disable the builtin web UI and redirect all visitors of `/` to given URL.
- **`codec.alphabet` and `codec.block_size`** — These values are used to initialize the codec that generates the short URLs. Should be left alone after you start to using the shortener.


## User Management

You need at least one account before anyone can log in. Accounts can be managed with these interactive commands: `useradd`, `usermod` and `userdel`. Only admin users can use the API to manage users. Otherwise they must be created from the CLI.

Check `--help` for the full list of commands and options.

## API Endpoints

Most endpoints require authentication. The examples below use a bearer token in the `Authorization` header.[^auth]

### 1. Login

- **URL**: `/api/login`
- **Method**: POST
- **Authentication**: None
- **Request Body**: JSON with `username` and `password` (strings, required).
- **Response**: A bearer token.

**Example Request:**
```http
POST /api/login
Content-Type: application/json

{
  "username": "alice",
  "password": "<secret>"
}
```

**Response:**
```http
HTTP/1.1 201 Created
Content-Type: application/json

{
  "token": "<token>"
}
```

### 2. Logout

- **URL**: `/api/logout`
- **Method**: POST
- **Authentication**: Bearer token
- **Query Parameters**:
  - `all` (boolean, optional): when `true`, revoke all tokens for the authenticated user. When omitted or `false`, only the current bearer token is revoked.
- **Response**: `204 No Content`

**Example Request:**
```http
POST /api/logout
Authorization: Bearer <token>
```

**Response:**
```http
HTTP/1.1 204 No Content
```

### 3. Create a new short link

- **URL**: `/api/links`
- **Method**: POST
- **Authentication**: Bearer token
- **Request Body**: JSON with a `url` field (string, required).
- **Response**: The created short link.

**Example Request:**
```http
POST /api/links
Authorization: Bearer <token>
Content-Type: application/json

{
  "url": "https://example.com"
}
```

**Response:**
```http
HTTP/1.1 201 Created
Content-Type: application/json

{
  "id": "abcde",
  "short_url": "https://short.dev/abcde",
  "url": "https://example.com",
  "visits": 0,
  "created_at": "2023-04-20T06:09:00Z"
}
```

### 4. Retrieve links created by a user

- **URL**: `/api/links`
- **Method**: GET
- **Authentication**: Bearer token
- **Query Parameters**:
  - `limit` (integer, optional): default `10`, maximum `100`
  - `offset` (integer, optional): default `0`
- **Response**: List of the user's short links with pagination details.

**Example Request:**
```http
GET /api/links?limit=10&offset=0
Authorization: Bearer <token>
```

**Response:**
```http
HTTP/1.1 200 OK
Content-Type: application/json

{
  "results": [
    {
      "id": "abcde",
      "short_url": "https://short.dev/abcde",
      "url": "https://example.com",
      "visits": 5,
      "created_at": "2023-04-20T06:09:00Z"
    }
  ],
  "total": 1,
  "limit": 10,
  "offset": 0
}
```

### 5. Retrieve link details

- **URL**: `/api/links/{id}`
- **Method**: GET
- **Authentication**: Bearer token
- **Response**: Details for the requested short link.

**Example Request:**
```http
GET /api/links/abcde
Authorization: Bearer <token>
```

**Response:**
```http
HTTP/1.1 200 OK
Content-Type: application/json

{
  "id": "abcde",
  "short_url": "https://short.dev/abcde",
  "url": "https://example.com",
  "visits": 5,
  "created_at": "2023-04-20T06:09:00Z"
}
```

### 6. Delete a short link

- **URL**: `/api/links/{id}`
- **Method**: DELETE
- **Authentication**: Bearer token
- **Response**: `204 No Content`

**Example Request:**
```http
DELETE /api/links/abcde
Authorization: Bearer <token>
```

**Response:**
```http
HTTP/1.1 204 No Content
```

### 7. User management (admin)

These endpoints require an authenticated admin user.

#### List users

- **URL**: `/api/users`
- **Method**: GET
- **Authentication**: Bearer token (admin)

**Response:**
```http
HTTP/1.1 200 OK
Content-Type: application/json

{
  "results": [
    {
      "username": "alice",
      "is_admin": true,
      "created_at": "2023-04-20T06:09:00Z"
    }
  ]
}
```

#### Create a user

- **URL**: `/api/users`
- **Method**: POST
- **Authentication**: Bearer token (admin)
- **Request Body**: JSON with `username` and `password` (strings, required).

**Response:**
```http
HTTP/1.1 201 Created
Content-Type: application/json

{
  "username": "bob",
  "is_admin": false,
  "created_at": "2023-04-20T06:09:00Z"
}
```

#### Get or update a user

- **URL**: `/api/users/{username}`
- **Methods**: GET, PATCH
- **Authentication**: Bearer token (admin)
- **Request Body** (PATCH, optional): JSON with a `password` field.

**Response:**
```http
HTTP/1.1 200 OK
Content-Type: application/json

{
  "username": "bob",
  "is_admin": false,
  "created_at": "2023-04-20T06:09:00Z"
}
```

#### Delete a user

- **URL**: `/api/users/{username}`
- **Method**: DELETE
- **Authentication**: Bearer token (admin)
- **Response**: `204 No Content`

Admin users cannot be deleted using the API. Use the CLI to do that.

#### Note: Basic Auth
HTTP Basic Authentication is also supported on authenticated endpoints. It exists as a convenience feature for simple scripts and automations. Token authentication is recommended for typical use cases.


## License
This project is licensed under the [MIT License](https://github.com/git/git-scm.com/blob/main/MIT-LICENSE.txt). The MIT License is a permissive open-source license that allows you to freely use, modify, and distribute this software for both commercial and non-commercial purposes, provided you include the original copyright notice and disclaimer. Feel free to explore, contribute, and build upon this project with confidence under the terms of the MIT License.
