package db

// AccessKeySourceStorageGlobal reads a key's value from a secret that a
// global secret storage grants the key's project directly. SourceStorageKey
// holds the JSON-encoded GlobalCredentialExternalReference; SourceStorageID
// stays empty because it refers to project storages only.
const AccessKeySourceStorageGlobal AccessKeySourceStorageType = "global"
