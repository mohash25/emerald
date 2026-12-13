package postgres

// ModelSyncLock is a database-scoped advisory lock. Schema sync takes it
// exclusively, while document inserts take it in shared mode before loading
// metadata and hold it until commit.
const ModelSyncLock int64 = 0x454d45525343484d
