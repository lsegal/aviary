# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.65'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.65/aviary_v1.0.65_darwin_arm64.tar.gz'
      sha256 '60e72dc6570325203b3d586d26798c842be3dea6d52e657a075fe4333cfd0046'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.65/aviary_v1.0.65_darwin_amd64.tar.gz'
      sha256 '8e4e2e58c11cef4abd441ae63efc599b4f21ae05e39d3b522d2bb6c3aef9fab8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.65/aviary_v1.0.65_linux_arm64.tar.gz'
      sha256 'a5927f136c873ff4db6104f2ba96097ae9d92a8b22b7ac42eb822fa2d6d7c5fc'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.65/aviary_v1.0.65_linux_amd64.tar.gz'
      sha256 '78f37b63b8ed8e0189e19ea6eb6095afc5f6c0bd387b24969422de8444a56eab'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
