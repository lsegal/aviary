# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.125'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.125/aviary_v1.0.125_darwin_arm64.tar.gz'
      sha256 '81b2e80d2169bdad49dc587b8326db9717b2eab5255cee4736e1b312cbcb3cfa'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.125/aviary_v1.0.125_darwin_amd64.tar.gz'
      sha256 'bba942ecda176d681cfc83886a8cb5028a9ae39c22cbc6c99a38281f5de1c340'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.125/aviary_v1.0.125_linux_arm64.tar.gz'
      sha256 '3fb4e5580fd80df3d27dc1be1a47857e35e78641e94a9299f661c904bbdf357a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.125/aviary_v1.0.125_linux_amd64.tar.gz'
      sha256 '1d7c5e8ee4b9c2a8ea7f64ff512a4c951b79452cfc928895f9456f6f75bd232e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
