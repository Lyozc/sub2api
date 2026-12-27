-- Media entry groups own user credentials only. Provider groups, existing API
-- keys, prices, subscriptions and historical task bindings stay in place.
DO $$
DECLARE
    entry RECORD;
    entry_id BIGINT;
BEGIN
    FOR entry IN SELECT * FROM (VALUES
        ('media_image', '统一生图', '一把密钥调用可用的生图模型，按实际模型和分辨率计费。', 'Image generation', 'One key for available image models. Prices depend on the model and resolution.'),
        ('media_video', '统一视频', '一把密钥创建、查询和下载视频，按实际模型计费。', 'Video generation', 'One key for video generation, status and downloads. Prices depend on the model.')
    ) AS entries(platform, label, description, en_label, en_description)
    LOOP
        SELECT id INTO entry_id FROM groups
        WHERE platform = entry.platform AND deleted_at IS NULL ORDER BY id LIMIT 1;
        IF entry_id IS NULL THEN
            INSERT INTO groups (name, description, platform, i18n)
            VALUES (
                CASE WHEN EXISTS (SELECT 1 FROM groups WHERE name = entry.label)
                    THEN entry.label || ' · ' || entry.platform ELSE entry.label END,
                entry.description, entry.platform,
                jsonb_build_object('en', jsonb_build_object('name',entry.en_label,'description',entry.en_description))
            ) RETURNING id INTO entry_id;
        END IF;
        -- A disabled or exhausted key must not be bypassed by opening Studio.
        EXECUTE format('CREATE UNIQUE INDEX IF NOT EXISTS %I ON api_keys (user_id) WHERE group_id = %s AND deleted_at IS NULL',
            'api_keys_single_' || entry.platform, entry_id);
    END LOOP;
END $$;
