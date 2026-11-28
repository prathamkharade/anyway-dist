-- Storefront: phone/username identities, catalogue, inventory, orders, callbacks, settings.
DROP TABLE IF EXISTS items;

-- Customers sign in with phone only; admins with username + password.
ALTER TABLE users ALTER COLUMN email_enc DROP NOT NULL;
ALTER TABLE users ALTER COLUMN email_bidx DROP NOT NULL;
ALTER TABLE users ADD COLUMN username text UNIQUE CHECK (username ~ '^[a-z0-9_.-]{3,40}$');
ALTER TABLE users ADD COLUMN address_enc bytea;
COMMENT ON COLUMN users.address_enc IS 'PII (contact). AES-256-GCM, aad=users.address';

CREATE TABLE brands (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    name_hi    text NOT NULL DEFAULT '' CHECK (length(name_hi) <= 120),
    name_mr    text NOT NULL DEFAULT '' CHECK (length(name_mr) <= 120),
    photo_id   uuid REFERENCES media (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX brands_name ON brands (lower(name));

CREATE TABLE categories (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    name_hi    text NOT NULL DEFAULT '' CHECK (length(name_hi) <= 120),
    name_mr    text NOT NULL DEFAULT '' CHECK (length(name_mr) <= 120),
    photo_id   uuid REFERENCES media (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX categories_name ON categories (lower(name));

CREATE TABLE subcategories (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    category_id uuid NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    name_hi     text NOT NULL DEFAULT '' CHECK (length(name_hi) <= 120),
    name_mr     text NOT NULL DEFAULT '' CHECK (length(name_mr) <= 120),
    photo_id    uuid REFERENCES media (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX subcategories_name ON subcategories (category_id, lower(name));

CREATE TABLE products (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    brand_id       uuid NOT NULL REFERENCES brands (id) ON DELETE RESTRICT,
    category_id    uuid NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    subcategory_id uuid NOT NULL REFERENCES subcategories (id) ON DELETE RESTRICT,
    name           text NOT NULL CHECK (length(name) BETWEEN 1 AND 300),
    price_paise    bigint NOT NULL CHECK (price_paise >= 0),
    original_paise bigint CHECK (original_paise IS NULL OR original_paise >= 0),
    unit           int NOT NULL DEFAULT 1 CHECK (unit >= 1),
    description    text NOT NULL DEFAULT '' CHECK (length(description) <= 20000),
    photos         uuid[] NOT NULL DEFAULT '{}',
    active         boolean NOT NULL DEFAULT true,
    -- inventory: admin only, never rendered publicly
    stock_status   text NOT NULL DEFAULT 'in_stock' CHECK (stock_status IN ('in_stock', 'low', 'out_of_stock', 'on_order')),
    stock_qty      int NOT NULL DEFAULT 0 CHECK (stock_qty >= 0),
    stock_note     text NOT NULL DEFAULT '' CHECK (length(stock_note) <= 500),
    views          int NOT NULL DEFAULT 0,
    search         tsvector GENERATED ALWAYS AS (to_tsvector('simple', name || ' ' || description)) STORED,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX products_brand ON products (brand_id);
CREATE INDEX products_category ON products (category_id);
CREATE INDEX products_sub ON products (subcategory_id);
CREATE INDEX products_search ON products USING gin (search);
CREATE INDEX products_name_trgm ON products USING gin (name gin_trgm_ops);

CREATE TABLE orders (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status         text NOT NULL DEFAULT 'new'
                   CHECK (status IN ('new', 'called', 'confirmed', 'dispatched', 'delivered', 'cancelled')),
    name_enc       bytea NOT NULL,
    address_enc    bytea NOT NULL,
    note_enc       bytea,
    admin_note_enc bytea,
    total_paise    bigint NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX orders_owner ON orders (owner_id, created_at DESC, id DESC);
CREATE INDEX orders_status ON orders (status, created_at DESC);
COMMENT ON COLUMN orders.name_enc IS 'PII. aad=orders.name';
COMMENT ON COLUMN orders.address_enc IS 'PII. aad=orders.address';

CREATE TABLE order_items (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id    uuid NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id  uuid REFERENCES products (id) ON DELETE SET NULL,
    name        text NOT NULL,
    price_paise bigint NOT NULL,
    unit        int NOT NULL,
    qty         int NOT NULL CHECK (qty BETWEEN 1 AND 999)
);
CREATE INDEX order_items_order ON order_items (order_id);
CREATE INDEX order_items_product ON order_items (product_id);

CREATE TABLE callbacks (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id       uuid REFERENCES users (id) ON DELETE CASCADE, -- set when the requester was signed in
    name_enc       bytea NOT NULL,
    phone_enc      bytea NOT NULL,
    topic          text NOT NULL CHECK (topic IN ('price', 'fit', 'subsidy', 'repair', 'other')),
    preferred_time text NOT NULL CHECK (preferred_time IN ('now', 'morning', 'afternoon', 'evening')),
    product_id     uuid REFERENCES products (id) ON DELETE SET NULL,
    status         text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'done')),
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX callbacks_status ON callbacks (status, created_at DESC);
CREATE INDEX callbacks_created ON callbacks (created_at);

CREATE TABLE settings (
    key   text PRIMARY KEY,
    value text NOT NULL DEFAULT ''
);
