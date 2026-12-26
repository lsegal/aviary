# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.322'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.322/aviary_v1.0.322_darwin_arm64.tar.gz'
      sha256 '8fb8cee1863c682afdfdfad1eda7705630841b7f67d5ba10073d2339a767b268'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.322/aviary_v1.0.322_darwin_amd64.tar.gz'
      sha256 '9f1eff3dcf074285b34dc0201cac2204ad25f9dfcbcef678b49a1effdb5175eb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.322/aviary_v1.0.322_linux_arm64.tar.gz'
      sha256 '60e2b1ce5aa3e3c6122a1c6002d5c186503dec7bf0ac97d6b1b8325fb46350bb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.322/aviary_v1.0.322_linux_amd64.tar.gz'
      sha256 '905cb6943168fb33f5ab06b47d78477e6c74a9469338042d5f7d3dc70d860dcd'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
