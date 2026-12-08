package server

import (
	"net/http"
	"testing"
)

// TestIngressDomainAPI は、ingress の追加のホスト名(利用者が選ぶサブドメイン)の、追加・一覧・検査・他人からの見え方・削除を、HTTP の経路で確かめる。
func TestIngressDomainAPI(testingT *testing.T) {
	environment := newIngressTestEnvironment(testingT)
	ingressID := createIngress(environment)
	domainsPath := environment.basePath + "/" + ingressID + "/domains"

	// 追加できる(201)。固定の後ろ(-run)とベースドメインが付き、すぐに有効になる。
	statusCode, body := environment.ownerClient.call(http.MethodPost, domainsPath, `{"subdomain":" MyApp "}`)
	if statusCode != http.StatusCreated || body["hostname"] != "myapp-run.launchs.org" || body["status"] != "verified" || body["verifiedAt"] == nil {
		testingT.Fatalf("追加できるはず: %d %v", statusCode, body)
	}
	domainID := body["domainId"].(string)

	// 同じ名前の追加は 409(ホスト名ごと貼り付けても、同じ名前)。
	for _, taken := range []string{`{"subdomain":"myapp"}`, `{"subdomain":"myapp-run.launchs.org"}`} {
		if takenStatus, _ := environment.ownerClient.call(http.MethodPost, domainsPath, taken); takenStatus != http.StatusConflict {
			testingT.Errorf("%s は 409 のはず: %d", taken, takenStatus)
		}
	}
	// api は、固定の後ろが付くので、追加できる(api-run になる)。
	if apiStatus, apiBody := environment.ownerClient.call(http.MethodPost, domainsPath, `{"subdomain":"api"}`); apiStatus != http.StatusCreated || apiBody["hostname"] != "api-run.launchs.org" {
		testingT.Errorf("api は api-run として追加できるはず: %d %v", apiStatus, apiBody)
	}
	// 不正な形、外部のドメイン、短い名前、空は 400。
	for _, invalid := range []string{`{"subdomain":"a.b"}`, `{"subdomain":"app.example.com"}`, `{"subdomain":"ab"}`, `{"subdomain":"My_App"}`, `{}`} {
		if invalidStatus, _ := environment.ownerClient.call(http.MethodPost, domainsPath, invalid); invalidStatus != http.StatusBadRequest {
			testingT.Errorf("%s は 400 のはず: %d", invalid, invalidStatus)
		}
	}

	// 自分のドメイン(外部のドメイン)を追加できる(201)。整えられ、external が true で返る。同じドメインは 409。
	externalStatus, externalBody := environment.ownerClient.call(http.MethodPost, domainsPath, `{"hostname":" App.Example.com. "}`)
	if externalStatus != http.StatusCreated || externalBody["hostname"] != "app.example.com" || externalBody["external"] != true || externalBody["status"] != "verified" {
		testingT.Fatalf("外部のドメインを追加できるはず: %d %v", externalStatus, externalBody)
	}
	if takenStatus, _ := environment.ownerClient.call(http.MethodPost, domainsPath, `{"hostname":"app.example.com"}`); takenStatus != http.StatusConflict {
		testingT.Errorf("同じ外部のドメインは 409 のはず: %d", takenStatus)
	}
	// 外部のドメインとして、不正なもの(ベースドメインの下、IP、ワイルドカード、ドット無し、記号、subdomain との併用、どちらも無し)は 400。
	for _, invalid := range []string{`{"hostname":"x.launchs.org"}`, `{"hostname":"launchs.org"}`, `{"hostname":"192.168.1.1"}`, `{"hostname":"*.example.com"}`, `{"hostname":"localhost"}`, "{\"hostname\":\"a_b.example.com\"}", "{\"hostname\":\"a`b.example.com\"}", `{"hostname":"a.example.com","subdomain":"myapp2"}`} {
		if invalidStatus, _ := environment.ownerClient.call(http.MethodPost, domainsPath, invalid); invalidStatus != http.StatusBadRequest {
			testingT.Errorf("%s は 400 のはず: %d", invalid, invalidStatus)
		}
	}
	// 他人は、同じ外部のドメインを、確認済みとして追加できない(先に追加した人のもの)。
	if otherStatus, _ := environment.otherClient.call(http.MethodPost, domainsPath, `{"hostname":"app.example.com"}`); otherStatus != http.StatusNotFound {
		testingT.Errorf("他人の ingress には追加できない(404)のはず: %d", otherStatus)
	}

	// 一覧に出る(ベースドメインも返る)。他人からは 404。
	statusCode, body = environment.ownerClient.call(http.MethodGet, domainsPath, "")
	domains, _ := body["domains"].([]any)
	if statusCode != http.StatusOK || len(domains) != 3 || body["baseDomain"] != "launchs.org" {
		testingT.Fatalf("一覧に 3 つあるはず: %d %v", statusCode, body)
	}
	if otherStatus, _ := environment.otherClient.call(http.MethodGet, domainsPath, ""); otherStatus != http.StatusNotFound {
		testingT.Errorf("他人からは 404 のはず: %d", otherStatus)
	}
	if otherStatus, _ := environment.otherClient.call(http.MethodDelete, domainsPath+"/"+domainID, ""); otherStatus != http.StatusNotFound {
		testingT.Errorf("他人の削除は 404 のはず: %d", otherStatus)
	}

	// 削除できる。ルールが無い ingress なので、IngressRoute は作り直さない。
	if deleteStatus, _ := environment.ownerClient.call(http.MethodDelete, domainsPath+"/"+domainID, ""); deleteStatus != http.StatusOK {
		testingT.Errorf("削除できるはず: %d", deleteStatus)
	}
	if len(environment.starter.reappliedIngressIDs) != 0 {
		testingT.Errorf("ルールが無ければ、作り直さないはず: %v", environment.starter.reappliedIngressIDs)
	}
	if missingStatus, _ := environment.ownerClient.call(http.MethodDelete, domainsPath+"/"+domainID, ""); missingStatus != http.StatusNotFound {
		testingT.Errorf("無いものは 404 のはず: %d", missingStatus)
	}
}
