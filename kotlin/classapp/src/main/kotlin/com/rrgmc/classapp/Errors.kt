package com.rrgmc.classapp

import kotlinx.serialization.Serializable

/**
 * Base class of the errors raised by [ClassAppClient]. An instance of this class
 * itself, with a [java.io.IOException] as its cause, is a network failure.
 *
 * A missing or wrong argument is an [IllegalArgumentException] instead.
 */
public open class ClassAppException @JvmOverloads constructor(message: String, cause: Throwable? = null) :
    Exception(message, cause)

/** A single entry of the GraphQL `errors` array. */
@Serializable
public data class GraphQLError(val message: String = "", val name: String? = null)

/**
 * The server answered with a non-empty GraphQL `errors` array. ClassApp usually
 * sends these with a non-200 HTTP status, so [httpStatus] is informational only.
 */
public open class GraphQLException(public val errors: List<GraphQLError>, public val httpStatus: Int) :
    ClassAppException(
        when (errors.size) {
            0 -> "graphql error"
            1 -> errors[0].message
            else -> "${errors[0].message} (and ${errors.size - 1} more)"
        },
    )

/**
 * The session has expired: the server answered an authenticated request with HTTP
 * 401. A login never raises this; there a 401 is a rejected credential.
 */
public class UnauthorizedException(errors: List<GraphQLError>, httpStatus: Int) : GraphQLException(errors, httpStatus)

/** An HTTP status other than 200 without GraphQL errors, such as a gateway error. */
public class HttpStatusException(public val httpStatus: Int) : ClassAppException("unexpected HTTP status $httpStatus")

/**
 * A successful HTTP response that is not a GraphQL response, such as the sign-in
 * page of a public network.
 */
public class InvalidResponseException(message: String, cause: Throwable? = null) : ClassAppException(message, cause)

/** The response `data` did not have the expected shape. */
public class DecodeException(message: String, cause: Throwable? = null) : ClassAppException(message, cause)

/** The entity or message does not exist, or the user has no access to it. */
public class NotFoundException(message: String) : ClassAppException(message)
