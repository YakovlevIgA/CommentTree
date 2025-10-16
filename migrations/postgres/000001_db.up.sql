
CREATE EXTENSION IF NOT EXISTS ltree;


CREATE TABLE comments (
                          id BIGSERIAL PRIMARY KEY,
                          parent_id BIGINT NULL,
                          author VARCHAR(100) NOT NULL,
                          content TEXT NOT NULL,
                          created_at TIMESTAMP WITH TIME ZONE DEFAULT now(),
                          updated_at TIMESTAMP WITH TIME ZONE DEFAULT now(),
                          path LTREE
);

-- Индексы
CREATE INDEX idx_comments_path ON comments USING GIST(path);
CREATE INDEX idx_comments_author ON comments(author);
CREATE INDEX idx_comments_content_fts ON comments USING GIN(to_tsvector('russian', content));
