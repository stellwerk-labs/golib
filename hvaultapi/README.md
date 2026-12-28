# hvaultapi

`hvaultapi` provides a way to login and handle token lifecycle management.

Below an example of its usage.

```golang
logw, err := hlogger.NewLogger()
 if err != nil {
  log.Fatalf("Error building logger: %v", err)
 }
 defer hlogger.OnExit(logw.Logger)

logger := logw.Logger

ctx, cancel := context.WithCancel(context.Background())
defer cancel()

// don't use the httpClient here as wrapping modifies it in-place with vault specific settings
vaultHttpClient := vaulttrace.WrapHTTPClient(httptrace.WrapClient(&http.Client{}))
hvaultapiClient, err := hvaultapi.NewWithDefaults(conf.VaultPrefix, conf.VaultTokenPath, conf.VaultRole, vaultHttpClient, logger)
if err != nil {
  sugar.Fatalw("Error initializing vault client", "err", err)
}

hvaultapiClient.WaitUntilReady(ctx)

go hvaultapiClient.PeriodicallyRenewToken(ctx)

vaultApiClient := hvaultapiClient.Client()
```

`NewWithDefaults` logs in at the auth method `kubernetes`. Use `NewWithAuthMount` when the Kubernetes or JWT auth method has another path.

Code to handle token management has been taken from: [hashicorp/vault-examples](https://github.com/hashicorp/vault-examples/blob/main/examples/token-renewal/go/example.go) repo.

Mount paths are slash-separated segments. Empty segments, dot segments, whitespace,
and percent escapes are rejected before making a Vault request. Call
`ValidateMountPath` for KV and Transit configuration as well as auth.

For a token file, write the complete token to a protected temporary file and
rename it into place in the same directory. Empty input does not replace the
current token. File readiness confirms that a token was loaded. The first Vault
operation confirms its permissions. During reauthentication failures the client
retains its last token and keeps retrying until the caller cancels its context.
Authentication and renewal logs include the HTTP status when available and omit
Vault response bodies.
