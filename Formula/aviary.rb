# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.283'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.283/aviary_v1.0.283_darwin_arm64.tar.gz'
      sha256 '2b6560cc4773c3c968e5bc15f77b37aadf45ef7ad25ed298fb2ede57d75e4dfb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.283/aviary_v1.0.283_darwin_amd64.tar.gz'
      sha256 '566b34735a3884bab3bba34221f73c59f2c67750a52e9cac182af233ab00a5e8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.283/aviary_v1.0.283_linux_arm64.tar.gz'
      sha256 'a97a7016b0b7104efc1c3cbc806415f0d76f74feda64197406373a12e612144f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.283/aviary_v1.0.283_linux_amd64.tar.gz'
      sha256 '15bc77abe2c064490885d7933f0f7c606ffa388cf0c1a565702062de4803f130'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
