# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.78'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.78/aviary_v1.0.78_darwin_arm64.tar.gz'
      sha256 'b31f2b800bf733cb696079bf764b657937f2f9597ee2e4936952f00d65ce4f7d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.78/aviary_v1.0.78_darwin_amd64.tar.gz'
      sha256 'a01d9a7521101d5dda920bdad5c2953147b8afd6cc20a61c59b55386c793d264'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.78/aviary_v1.0.78_linux_arm64.tar.gz'
      sha256 '75daec21bf58d5ca268392ae7c1ddc486c65c8f8e84becec0eb32aecb688e5ff'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.78/aviary_v1.0.78_linux_amd64.tar.gz'
      sha256 '4218f1e8b680ec9f2791075295974a51ee3d504077dec4470697b502b4358322'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
