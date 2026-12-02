# 仓库产物归档

把维护者会继续使用的审查决定和上游机器台账保存在 `docs/reviews/`。`UPSTREAM_PRS.json` 中的冻结提交、净补丁摘要和关闭状态供后续同步复核。原始日志、截图、构建产物及临时补丁放在仓库根目录的 `artifacts/`、`diagnostics/` 或 `verification/`，按需上传到产生它们的 CI run，或保存到有访问控制的对象存储。链接应指向具体的运行或归档对象，并附上对应的提交 SHA。

`make check-repository-hygiene` 检查 Git 下标。CI 在 `repository-checks` artifact 中保留 14 天的文档与仓库卫生检查日志。Docker 根目录构建上下文也会跳过这些产物。

核对近期上游同步台账的固定补丁及提交祖先关系时，使用包含所需历史的 Git 检出。

```sh
python3 tools/verify-upstream-ledger.py \
  --ledger docs/reviews/upstream-sync-20261202/UPSTREAM_PRS.json --require-ancestry
```

## 历史产物

清理前的归档快照为 `f0509e465887b831eb4111909afb6845fdc84aa6`，保存三个产物目录以及根目录的 `DIFF_FILE`、`MODIFIED_FILE`、`ROLLBACK.sh` 和 `VERIFICATION.txt`。早期审查说明中保留的诊断路径以解包目录为根。[归档运行记录](https://github.com/DR-lin-eng/sub2api-no2api/actions/workflows/archive-repository-artifacts.yml)

`Archive Repository Artifacts` 工作流按完整提交 SHA 提取原始文件，使用接收者的 PEM 公钥证书加密，保留 CI artifact 90 天。原始材料和私钥只应保存在有访问控制的存储中。维护者可为仍可检出的提交补建归档，将 `recipient.pem` 替换为自己的公钥证书。

```sh
gh workflow run archive-repository-artifacts.yml --ref main \
  -f source_sha=f0509e465887b831eb4111909afb6845fdc84aa6 \
  -f recipient_certificate="$(cat recipient.pem)"
```

下载运行的 artifact 后，用 OpenSSL 3 和接收者私钥解密。在单独的目录中核对摘要、解包和查看原始记录。

```sh
openssl cms -decrypt -binary -inform DER \
  -in repository-artifacts.tar.gz.cms -recip recipient.pem -inkey archive-key.pem \
  -out repository-artifacts.tar.gz
shasum -a 256 -c SHA256SUMS
mkdir -p extracted
tar -xzf repository-artifacts.tar.gz -C extracted
```
