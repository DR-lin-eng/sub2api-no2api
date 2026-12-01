-- Optional per-pricing opt-in for upstream #7573: when true, unset channel
-- image input/output prices keep the catalog image prices. The constant default
-- is metadata-only on PostgreSQL 11+ (no table rewrite), and false keeps the
-- existing contract (unset image output bills at 0, unset image input falls
-- back to the text input price), so upgraded channels bill unchanged.
ALTER TABLE channel_model_pricing
    ADD COLUMN IF NOT EXISTS inherit_catalog_image_prices BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN channel_model_pricing.inherit_catalog_image_prices IS
    'When true, unset image_input_price/image_output_price inherit catalog image prices; false zeroes them (legacy)';
