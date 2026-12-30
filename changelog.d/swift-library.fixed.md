- Kotlin and Java: the login calls of a client that already has a token no longer send it. A wrong
  password there is now a `GraphQLException` instead of an `UnauthorizedException`.
