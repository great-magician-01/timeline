-- 0027_registration_review：账号状态增加 pending（待审核）与 rejected（已拒绝）。
-- 注册后账号为 pending，管理员审核通过后变为 active；被拒绝为 rejected。
ALTER TABLE "user".users DROP CONSTRAINT users_status_check;
ALTER TABLE "user".users ADD CONSTRAINT users_status_check
    CHECK (status IN ('active', 'suspended', 'pending', 'rejected'));

ALTER TABLE "user".users DROP CONSTRAINT users_suspension_check;
ALTER TABLE "user".users ADD CONSTRAINT users_suspension_check
    CHECK (
        (status = 'suspended' AND suspended_at IS NOT NULL)
        OR (status IN ('active', 'pending', 'rejected') AND suspended_at IS NULL)
    );
