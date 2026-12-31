// Initializes isolated per-service MongoDB databases and scoped users.
// Runs automatically on first MongoDB startup via /docker-entrypoint-initdb.d/.

function ensureUser(dbName, username, password) {
  const targetDb = db.getSiblingDB(dbName);
  const existing = targetDb.getUser(username);
  if (!existing) {
    targetDb.createUser({
      user: username,
      pwd: password,
      roles: [{ role: 'readWrite', db: dbName }],
    });
    print(`Created user ${username} on ${dbName}`);
  } else {
    print(`User ${username} already exists on ${dbName}`);
  }
}

const authPass = process.env.AUTH_MONGO_PASS || 'authpass-dev-change-me';
const photoPass = process.env.PHOTO_MONGO_PASS || 'photopass-dev-change-me';
const searchPass = process.env.SEARCH_MONGO_PASS || 'searchpass-dev-change-me';

ensureUser('auth_db', 'auth_user', authPass);
ensureUser('photo_db', 'photo_user', photoPass);
ensureUser('search_db', 'search_user', searchPass);
