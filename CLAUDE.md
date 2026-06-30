# Cloudify — CLAUDE.md

## Overview

Flutter photo management app (`cloudify_app`) with upload/library/sharing capabilities. Uses an API key (`X-Vault-Key` header) for authentication to a backend. Has two companion Go services: `gallerify` (gallery/embed server) and `cloudify-vault` (vault/auth service).

Flutter app lives in `cloudify_app/` subdirectory.

## Commands

```bash
cd cloudify_app
flutter pub get
flutter run
flutter run -d ios
flutter run -d android
flutter build apk
flutter build ios
flutter analyze
```

## Flutter App Structure

```
cloudify_app/lib/
├── main.dart
├── core/
│   └── api_client.dart      # Dio HTTP client, X-Vault-Key header auth
├── modules/
│   ├── upload/              # Photo upload flow
│   │   └── upload_screen.dart
│   ├── library/             # Photo library browsing
│   │   └── library_screen.dart
│   ├── receive/             # Receive/share from other apps
│   └── settings/
└── main.dart
```

## Key Dependencies

- `dio` — HTTP client
- `provider` — state management
- `photo_manager` — device photo library access
- `mobile_scanner` — QR code scanning
- `share_plus` — sharing
- `file_picker` — file picking
- `archive` — ZIP/archive support

## Backend Services (Go)

```bash
# gallerify — gallery embedding server
cd gallerify
go build -o bin/gallerify ./cmd/...
make build

# cloudify-vault — vault/auth service
cd cloudify-vault
go build -o bin/vault ./cmd/...
make build
```

## API Auth

All requests use `X-Vault-Key` header. Set API key at app startup (stored in SharedPreferences).
