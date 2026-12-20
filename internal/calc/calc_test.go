package calc

import (
	"errors"
	"strings"
	"testing"
)

type evalCase struct {
	name    string
	expr    string
	hasAns  bool
	ans     int64
	want    int64
	wantErr Code
}

func ansOf(v int64) *int64 { return &v }

var evalTableCases = []evalCase{
	// Results (all 30 required cases)
	{name: "plain_1240", expr: "1240", want: 124000},
	{name: "sub_1240_620", expr: "1240 - 620", want: 62000},
	{name: "div_1800_3", expr: "1800 / 3", want: 60000},
	{name: "mul_add_chain", expr: "250 * 2 + 175 + 80", want: 75500},
	{name: "decimal_01_02", expr: "0.1 + 0.2", want: 30},
	{name: "div_100_3", expr: "100 / 3", want: 3333},
	{name: "div_100_3_mul_3", expr: "100 / 3 * 3", want: 10000},
	{name: "pct_add_950_18", expr: "950 + 18%", want: 112100},
	{name: "pct_sub_950_18", expr: "950 - 18%", want: 77900},
	{name: "pct_mul_200_7_5", expr: "200 * 7.5%", want: 1500},
	{name: "pct_alone_50", expr: "50%", want: 50},
	{name: "pct_div_200_50", expr: "200 / 50%", want: 40000},
	{name: "pct_group_150", expr: "(100 + 50)%", want: 150},
	{name: "pct_chain_5_10_10", expr: "5 + 10% + 10%", want: 605},
	{name: "pct_prec_950_2_18", expr: "950 + 2 * 18%", want: 95036},
	{name: "pct_prec_10_5_10", expr: "10 + 5 * 10%", want: 1050},
	{name: "pct_sub_2_50", expr: "2 - 50%", want: 100},
	{name: "round_1_005_mul_1", expr: "1.005 * 1", want: 101},
	{name: "round_0_005", expr: "0.005", want: 1},
	{name: "round_neg_0_005", expr: "-0.005", want: -1},
	{name: "round_0_123456_mul_1", expr: "0.123456 * 1", want: 12},
	{name: "unary_neg_5_plus_8", expr: "-5 + 8", want: 300},
	{name: "unary_after_mul", expr: "3 * -2", want: -600},
	{name: "unicode_ops", expr: "10 × 3 ÷ 2 − 1", want: 1400},
	{name: "comma_1240_sub_40", expr: "1,240 - 40", want: 120000},
	{name: "comma_indian_1240000", expr: "12,40,000", want: 124000000},
	{name: "comma_western_1240000", expr: "1,240,000", want: 124000000},
	{name: "comma_indian_dec", expr: "1,24,000.50", want: 12400050},
	{name: "rupee_prefix_250", expr: "₹250", want: 25000},
	{name: "max_minor_exact", expr: "999999999.99", want: 99999999999},

	// With ans (all 7 required cases)
	{name: "ans_cont_sub", expr: "- 620", hasAns: true, ans: 124000, want: 62000},
	{name: "ans_cont_add", expr: "+ 120", hasAns: true, ans: 62000, want: 74000},
	{name: "ans_cont_mul", expr: "* 2", hasAns: true, ans: 62000, want: 124000},
	{name: "ans_cont_div", expr: "/ 4", hasAns: true, ans: 62000, want: 15500},
	{name: "ans_cont_pct", expr: "+ 18%", hasAns: true, ans: 95000, want: 112100},
	{name: "ans_word_mul", expr: "ans * 2", hasAns: true, ans: 100, want: 200},
	{name: "ans_leading_minus_cont", expr: "-5 + 8", hasAns: true, ans: 10000, want: 10300},

	// too_large (all 4 required cases)
	{name: "too_large_literal", expr: "1000000000", wantErr: CodeTooLarge},
	{name: "too_large_sum", expr: "999999999.99 + 0.01", wantErr: CodeTooLarge},
	{name: "too_large_intermediate", expr: "999999999.99 * 2 / 2", wantErr: CodeTooLarge},
	{name: "too_large_negative", expr: "-1000000000", wantErr: CodeTooLarge},

	// divide_zero (all 3 required cases)
	{name: "div_zero_literal", expr: "1 / 0", wantErr: CodeDivideZero},
	{name: "div_zero_expr", expr: "1 / (2 - 2)", wantErr: CodeDivideZero},
	{name: "div_zero_pct", expr: "5 / 0%", wantErr: CodeDivideZero},

	// syntax (all 21 required cases)
	{name: "syntax_empty", expr: "", wantErr: CodeSyntax},
	{name: "syntax_spaces", expr: "   ", wantErr: CodeSyntax},
	{name: "syntax_trailing_op", expr: "1 +", wantErr: CodeSyntax},
	{name: "syntax_unclosed_paren", expr: "(1", wantErr: CodeSyntax},
	{name: "syntax_extra_rparen", expr: "1)", wantErr: CodeSyntax},
	{name: "syntax_double_dot", expr: "1..2", wantErr: CodeSyntax},
	{name: "syntax_letters", expr: "abc", wantErr: CodeSyntax},
	{name: "syntax_comma_1_2_3", expr: "1,2,3", wantErr: CodeSyntax},
	{name: "syntax_comma_12_34", expr: "12,34", wantErr: CodeSyntax},
	{name: "syntax_double_minus", expr: "--5", wantErr: CodeSyntax},
	{name: "syntax_sub_neg", expr: "5 - -2", wantErr: CodeSyntax},
	{name: "syntax_add_neg", expr: "5 + -2", wantErr: CodeSyntax},
	{name: "syntax_adjacent_nums", expr: "5 5", wantErr: CodeSyntax},
	{name: "syntax_double_op", expr: "1 + * 2", wantErr: CodeSyntax},
	{name: "syntax_lone_pct", expr: "%", wantErr: CodeSyntax},
	{name: "syntax_double_pct", expr: "5%%", wantErr: CodeSyntax},
	{name: "syntax_seven_decimals", expr: "0.1234567", wantErr: CodeSyntax},
	{name: "syntax_lead_plus_no_ans", expr: "+ 120", wantErr: CodeSyntax},
	{name: "syntax_lead_mul_no_ans", expr: "* 2", wantErr: CodeSyntax},
	{name: "syntax_lead_div_no_ans", expr: "/ 2", wantErr: CodeSyntax},
	{name: "syntax_ans_no_ans", expr: "ans", wantErr: CodeSyntax},

	// Length limits (200 pass, 201 fail)
	{name: "len_200_ok", expr: "10" + strings.Repeat("+1", 99), want: 10900},
	{name: "len_201_syntax", expr: "100" + strings.Repeat("+1", 99), wantErr: CodeSyntax},

	// Nesting limits (20 pass, 21 fail)
	{name: "nest_20_ok", expr: strings.Repeat("(", 20) + "1" + strings.Repeat(")", 20), want: 100},
	{name: "nest_21_syntax", expr: strings.Repeat("(", 21) + "1" + strings.Repeat(")", 21), wantErr: CodeSyntax},

	// Additional edge and mutation-catching cases
	{name: "div_round_pos_2_3", expr: "2 / 3 * 10000", want: 666667},
	{name: "div_round_neg_2_3", expr: "-2 / 3 * 10000", want: -666667},
	{name: "div_round_half_pos", expr: "1 / 2000000 * 10000", want: 1},
	{name: "div_round_half_neg", expr: "-1 / 2000000 * 10000", want: -1},
	{name: "prec_add_mul", expr: "2 + 3 * 4", want: 1400},
	{name: "pct_prec_left_of_mul", expr: "950 + 18% * 2", want: 95036},
	{name: "leading_dot", expr: ".5", want: 50},
	{name: "trailing_dot", expr: "12.", want: 1200},
	{name: "zero_result", expr: "0", want: 0},
	{name: "neg_zero_result", expr: "-0", want: 0},
	{name: "rupee_commas", expr: "₹1,24,000.50", want: 12400050},
	{name: "rupee_space", expr: "₹ 250", want: 25000},
	{name: "unary_in_parens", expr: "10 + (-5)", want: 500},
	{name: "unary_neg_group", expr: "-(-5)", want: 500},
	{name: "unary_after_div", expr: "10 / -2", want: -500},
	{name: "two_lines_rounded_ans", expr: "* 3", hasAns: true, ans: 3333, want: 9999},
	{name: "whitespace_everywhere", expr: "  10 \t +  ( 20  *  3 )  ", want: 7000},
	{name: "unicode_lead_minus_ans", expr: "− 620", hasAns: true, ans: 124000, want: 62000},
	{name: "unicode_lead_mul_ans", expr: "× 2", hasAns: true, ans: 62000, want: 124000},
	{name: "unicode_lead_div_ans", expr: "÷ 4", hasAns: true, ans: 62000, want: 15500},
	{name: "syntax_ans_upper", expr: "ANS", wantErr: CodeSyntax},
	{name: "syntax_rupee_alone", expr: "₹", wantErr: CodeSyntax},
	{name: "syntax_comma_in_frac", expr: "1.2,3", wantErr: CodeSyntax},
}

func TestEvalTable(t *testing.T) {
	for _, tc := range evalTableCases {
		t.Run(tc.name, func(t *testing.T) {
			var ansPtr *int64
			if tc.hasAns {
				ansPtr = ansOf(tc.ans)
			}
			got, err := Eval(tc.expr, ansPtr)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("Eval(%q) = %d, want error %q", tc.expr, got.Minor, tc.wantErr)
				}
				var ce *Error
				if !errors.As(err, &ce) {
					t.Fatalf("Eval(%q) error type %T is not *calc.Error", tc.expr, err)
				}
				if ce.Code != tc.wantErr {
					t.Fatalf("Eval(%q) error code = %q, want %q (%v)", tc.expr, ce.Code, tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Eval(%q) unexpected error: %v", tc.expr, err)
			}
			if got.Minor != tc.want {
				t.Fatalf("Eval(%q) = %d, want %d", tc.expr, got.Minor, tc.want)
			}
		})
	}
}

func TestEvalUnicodeOperatorEquivalence(t *testing.T) {
	pairs := [][2]string{
		{"1240 - 620", "1240 − 620"},
		{"250 * 2", "250 × 2"},
		{"1800 / 3", "1800 ÷ 3"},
		{"10 * 3 / 2 - 1", "10 × 3 ÷ 2 − 1"},
		{"3 * -2", "3 × −2"},
	}
	for _, p := range pairs {
		t.Run(p[0], func(t *testing.T) {
			a, err := Eval(p[0], nil)
			if err != nil {
				t.Fatalf("Eval(%q) failed: %v", p[0], err)
			}
			b, err := Eval(p[1], nil)
			if err != nil {
				t.Fatalf("Eval(%q) failed: %v", p[1], err)
			}
			if a.Minor != b.Minor {
				t.Fatalf("Eval(%q) = %d != Eval(%q) = %d", p[0], a.Minor, p[1], b.Minor)
			}
		})
	}
}
