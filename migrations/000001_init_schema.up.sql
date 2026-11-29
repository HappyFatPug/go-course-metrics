CREATE TYPE metric_type AS ENUM ('counter', 'gauge');

CREATE TABLE metric (
    id VARCHAR(255) NOT NULL,
    type metric_type NOT NULL,
    delta BIGINT,
    value DOUBLE PRECISION,
    PRIMARY KEY (id, type),
    CONSTRAINT metric_one_of_value_delta CHECK (num_nonnulls(delta, value) = 1)
);
