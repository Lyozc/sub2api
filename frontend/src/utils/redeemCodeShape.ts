/**
 * 判断输入是否像系统生成的兑换码，用于 ⌘K 命令面板决定是否提供"立即兑换"。
 *
 * 系统生成的兑换码有两种格式：
 *   - 后台批量生成：32 位十六进制（GenerateRedeemCode）
 *   - 旧版生成器：XXXXXXXX-XXXXXXXX-XXXXXXXX-XXXXXXXX（GenerateRandomCode）
 * 管理员自定义的兑换码（create-and-redeem）格式不固定，这里不去猜，
 * 用户可以在金库页或兑换页的输入框里兑换。
 *
 * 判断故意从严：兑换失败会计入后端的错误次数（10 分钟内 30 次失败会被锁定），
 * 所以宁可漏判，也不能把模型名、密钥名之类的搜索词当成兑换码提交。
 */
const HEX32 = /^[0-9a-f]{32}$/i
const DASHED_HEX = /^[0-9a-f]{8}(?:-[0-9a-f]{8}){3}$/i

export function looksLikeRedeemCode(input: string): boolean {
  const value = input.trim()
  return HEX32.test(value) || DASHED_HEX.test(value)
}
