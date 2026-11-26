package password

// cost is the bcrypt work factor for password hashes (bcrypt's default).
const cost = 10

// unknownUserSecretBytes is the length of the random secret behind the hash
// unknown users are checked against.
const unknownUserSecretBytes = 32
