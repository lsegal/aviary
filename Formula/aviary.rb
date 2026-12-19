# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.238'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.238/aviary_v1.0.238_darwin_arm64.tar.gz'
      sha256 '69358c25de891843ae065ab2b3256f856f8f413858defd8d1d66d1255bb57a27'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.238/aviary_v1.0.238_darwin_amd64.tar.gz'
      sha256 '97cced815b913514718a7fdb16ac7c98e1814eb9ed0377f369bcaffd70dcc9d8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.238/aviary_v1.0.238_linux_arm64.tar.gz'
      sha256 '88ca2d41624938d17c2b0f0ae7bf8d5a995cc1f8b09b4399bc1b4c92d3d35403'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.238/aviary_v1.0.238_linux_amd64.tar.gz'
      sha256 '3aee8e719558083835f56bba61cf1f7fcfeae6e9f50721acb5e17b492ec5e28d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
