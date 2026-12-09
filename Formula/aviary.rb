# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.134'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.134/aviary_v1.0.134_darwin_arm64.tar.gz'
      sha256 '82999ed8ee7ae84b2c47499c7e35468ae90cd0b692c9f5060d5f37ec9db5ffef'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.134/aviary_v1.0.134_darwin_amd64.tar.gz'
      sha256 'bcc681f2c8028d51eb33fcd16c35d7ae51b5f3445cbe677a32c0eaddc5f2c276'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.134/aviary_v1.0.134_linux_arm64.tar.gz'
      sha256 '1bbe15eafb2cc71cc6528bfd3be5418ab077c14658be4b1a569fdba0a1da582a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.134/aviary_v1.0.134_linux_amd64.tar.gz'
      sha256 '91315495b5fff66b74b6edfdc2362ebf28eaf10f24f19195fc4387575c364165'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
