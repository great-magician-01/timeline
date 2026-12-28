package router

import (
	"net/http"
	"strings"
	"testing"
)

// 基线：super-admin 合并后的 b6fed97 共 110 条 /api/v1 路由（GET 45 / POST 65），
// 私信新增 11 条后为 121 条（GET 50 / POST 71）；置顶新增 3 条后为 124 条（GET 50 / POST 74）；
// 收藏新增 7 条后为 131 条（GET 52 / POST 79）；主页横幅移除新增 1 条后为 132 条（GET 52 / POST 80）；
// 实时事件流新增 1 条后为 133 条（GET 53 / POST 80）；
// 群聊新增 16 条后为 149 条（GET 58 / POST 91）；
// 个人网盘与文章附件精确解除新增 11 条后为 160 条（GET 61 / POST 99）；
// 注册审核通过/拒绝新增 2 条后为 162 条（GET 61 / POST 101）；
// 管理端 IP 访问日志新增 1 条后为 163 条（GET 62 / POST 101）；
// 外部 Agent 新增 4 条（GET 凭证列表 1 / POST 模式切换、签发、吊销 3）后为 167 条（GET 63 / POST 104）。
const baselineRouteCount = 167

func TestRouteTableBaselineAndPolicies(t *testing.T) {
	routes := Routes()
	if len(routes) != baselineRouteCount {
		t.Fatalf("路由数量 = %d，期望基线 %d；新增/删除路由必须同步更新本测试", len(routes), baselineRouteCount)
	}

	seen := make(map[string]bool, len(routes))
	methods := map[string]int{}
	policyCount := map[Policy]int{}
	for _, route := range routes {
		key := route.Method + " " + route.Path
		if seen[key] {
			t.Errorf("重复路由: %s", key)
		}
		seen[key] = true
		methods[route.Method]++
		policyCount[route.Policy]++

		if route.Handler == nil {
			t.Errorf("路由 %s 缺少处理器", key)
			continue
		}
		if !strings.HasPrefix(route.Path, "/") {
			t.Errorf("路由 %s 路径必须以 / 开头", key)
		}
		switch route.Method {
		case http.MethodGet:
			if isWritePolicy(route.Policy) {
				t.Errorf("GET 路由 %s 不应使用写策略 %v", key, route.Policy)
			}
		case http.MethodPost:
			if !isWritePolicy(route.Policy) {
				t.Errorf("POST 路由 %s 必须使用写策略，实际 %v", key, route.Policy)
			}
		default:
			t.Errorf("业务接口只允许 GET/POST，发现 %s %s", route.Method, route.Path)
		}
	}

	if methods[http.MethodGet] != 63 || methods[http.MethodPost] != 104 {
		t.Fatalf("方法分布 = GET %d / POST %d，期望 63 / 104",
			methods[http.MethodGet], methods[http.MethodPost])
	}

	wantPolicy := map[Policy]int{
		Public:          1,
		Optional:        1,
		GuestWrite:      2,
		Login:           40,
		HumanWrite:      63,
		AdminRead:       21,
		AdminWrite:      37,
		SuperAdminWrite: 2,
	}
	for policy, want := range wantPolicy {
		if got := policyCount[policy]; got != want {
			t.Errorf("策略 %v 路由数 = %d，期望 %d", policy, got, want)
		}
	}
}

// TestGuestAccessibleRoutesLimitedToAuth 锁定「未登录什么都看不到」：
// 游客可调用的业务接口只有登录/注册所需配置、CSRF、登录与注册本身，
// 其余（含时间线、搜索、主页、帖子、评论、网盘与附件）全部要求登录。
func TestGuestAccessibleRoutesLimitedToAuth(t *testing.T) {
	allowed := map[string]bool{
		"GET /auth/config":    true,
		"GET /auth/csrf":      true,
		"POST /auth/login":    true,
		"POST /auth/register": true,
	}
	for _, route := range Routes() {
		guestOK := route.Policy == Public || route.Policy == Optional || route.Policy == GuestWrite
		key := route.Method + " " + route.Path
		if guestOK != allowed[key] {
			t.Errorf("路由 %s 游客可访问=%v，期望 %v（策略 %v）", key, guestOK, allowed[key], route.Policy)
		}
	}
}

func TestAdminRoutesUseAdminPolicies(t *testing.T) {
	for _, route := range Routes() {
		if !strings.HasPrefix(route.Path, "/admin/") {
			continue
		}
		switch route.Policy {
		case AdminRead, AdminWrite, SuperAdminWrite:
		default:
			t.Errorf("管理路由 %s %s 必须使用 Admin/SuperAdmin 策略，实际 %v",
				route.Method, route.Path, route.Policy)
		}
	}
}

func TestSuperAdminWriteOnlyGrantRevoke(t *testing.T) {
	want := map[string]bool{
		"POST /admin/users/:id/grant-admin":  true,
		"POST /admin/users/:id/revoke-admin": true,
	}
	got := map[string]bool{}
	for _, route := range Routes() {
		if route.Policy == SuperAdminWrite {
			got[route.Method+" "+route.Path] = true
		}
	}
	if len(got) != len(want) {
		t.Fatalf("SuperAdminWrite 路由 = %v，期望 %v", got, want)
	}
	for key := range want {
		if !got[key] {
			t.Errorf("缺少 SuperAdminWrite 路由 %s", key)
		}
	}
}

func isWritePolicy(p Policy) bool {
	switch p {
	case GuestWrite, HumanWrite, AdminWrite, SuperAdminWrite:
		return true
	default:
		return false
	}
}
