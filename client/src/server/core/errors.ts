export class ApplicationError extends Error {
    constructor(
        message: string,
        public readonly statusCode = 400,
        public readonly code = "APPLICATION_ERROR",
    ) {
        super(message);
        this.name = "ApplicationError";
    }
}

export class UnauthorizedError extends ApplicationError {
    constructor(message = "Unauthorized.") {
        super(message, 401, "UNAUTHORIZED");
    }
}

export class NotFoundError extends ApplicationError {
    constructor(message = "Resource not found.") {
        super(message, 404, "NOT_FOUND");
    }
}

export class ConflictError extends ApplicationError {
    constructor(message = "Conflict.") {
        super(message, 409, "CONFLICT");
    }
}

export class ForbiddenError extends ApplicationError {
    constructor(message = "Forbidden.") {
        super(message, 403, "FORBIDDEN");
    }
}
