# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.266'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.266/aviary_v1.0.266_darwin_arm64.tar.gz'
      sha256 'e5f6a46839c37083f9dcf06bdce84e3684696e81472931b9d7ad003fa615a021'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.266/aviary_v1.0.266_darwin_amd64.tar.gz'
      sha256 'acd392cd821caabd09ce6ad6d1777cef417dc0457bb609abda89836fdf2ac12c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.266/aviary_v1.0.266_linux_arm64.tar.gz'
      sha256 '955f71bc03197831d24edbc6915290ec42055f03557b996531d3eefb2b33fd1d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.266/aviary_v1.0.266_linux_amd64.tar.gz'
      sha256 '3fcad44c6b962807897b598a245586e940ae85618e36ac8363f31fb28a394254'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
