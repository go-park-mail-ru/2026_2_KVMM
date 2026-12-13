GRANT SELECT, INSERT, UPDATE ON sticker_pack, sticker TO kvmm_app;
GRANT SELECT, INSERT, DELETE ON profile_sticker_pack TO kvmm_app;
GRANT SELECT, INSERT ON message_sticker TO kvmm_app;
GRANT USAGE ON SEQUENCE sticker_pack_id_seq, sticker_id_seq TO kvmm_app;
