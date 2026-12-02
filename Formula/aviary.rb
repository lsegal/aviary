# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.66'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.66/aviary_v1.0.66_darwin_arm64.tar.gz'
      sha256 '702e226a9338235f7e6ddf35b4346ceed806a3dc57a6bbb09ede37cad54ae1ab'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.66/aviary_v1.0.66_darwin_amd64.tar.gz'
      sha256 '9d94f67c6b9100946d0383cdd70f09eb2a28cec916fcdc840beb225b3ca9eceb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.66/aviary_v1.0.66_linux_arm64.tar.gz'
      sha256 '52e941029b0de69d3668eb05b416a75fe3036bb7d6d10d559c6a02f9736fadaa'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.66/aviary_v1.0.66_linux_amd64.tar.gz'
      sha256 '3e7892d22a8194798f6191dbd206c8022184eb6b1f5f3e1f40eda6c62d708aaf'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
