# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.256'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.256/aviary_v1.0.256_darwin_arm64.tar.gz'
      sha256 '73a2358d1179c0ff20962fb8ab77e3b05e216ad009bd7d6a33199521f9a69c4e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.256/aviary_v1.0.256_darwin_amd64.tar.gz'
      sha256 '778e910629d7328ce932cab614ac28fb57dc27edf3537b0ff6ba67cf70aefaf3'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.256/aviary_v1.0.256_linux_arm64.tar.gz'
      sha256 'c9710d596d81e6a1e767e46978e8570b0de9a17f96c828d56d7524743a8c18bb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.256/aviary_v1.0.256_linux_amd64.tar.gz'
      sha256 '37696a6957a043525b48fd65b90d4713562ccbc37ce9741b160abdbe70cbc809'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
