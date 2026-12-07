# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.110'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.110/aviary_v1.0.110_darwin_arm64.tar.gz'
      sha256 '8c7f54183bed65cf632186e510cba3e941533b4148d2b28864168b3a2274dc4e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.110/aviary_v1.0.110_darwin_amd64.tar.gz'
      sha256 'bc95d71730a096d01402e81c64f9f10441269ea7865c48dc6ace5bf48cabd149'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.110/aviary_v1.0.110_linux_arm64.tar.gz'
      sha256 'd78f350684c01bb2bda7cfebd363dc095e8a7d2f6bcc37c62d3cf1af2345dfe4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.110/aviary_v1.0.110_linux_amd64.tar.gz'
      sha256 'cd6218bff37eef28d474eb97d044ad8a1cd880db235030bd14e380401ed5b4a6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
