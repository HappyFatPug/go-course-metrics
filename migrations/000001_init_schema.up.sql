CREATE TYPE metric_type AS ENUM ('counter', 'gauge');

CREATE TABLE metric (
    id VARCHAR(255) NOT NULL,
    type metric_type NOT NULL,
    delta INTEGER,
    value DOUBLE PRECISION,
    PRIMARY KEY (id, type)
);
